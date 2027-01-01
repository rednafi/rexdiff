// Command rexdiff shows the changes of a coding agent in a Rex pane next
// to the agent. You can send comments on changed lines to the agent.
//
//	rexdiff [flags] [repo]
//	rexdiff install
//	rexdiff uninstall
package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/rednafi/rexdiff/internal/proc"
	"github.com/rednafi/rexdiff/internal/review"
	"github.com/rednafi/rexdiff/internal/rex"
	"github.com/rednafi/rexdiff/internal/tui"
	"github.com/rednafi/rexdiff/internal/update"
	"github.com/rednafi/rexdiff/internal/vcs"
)

func main() {
	// Closing the pane sends SIGHUP. Cancel ctx on these signals so rexdiff
	// can remove its temporary files before it exits.
	//nolint:forbidigo // main makes the root context
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	// Read the environment only here.
	err := run(ctx, os.Environ(), os.Args[1:], os.Stdout, os.Stderr)
	if err != nil && ctx.Err() != nil {
		err = context.Cause(ctx)
	}
	stop()
	switch {
	case errors.Is(err, flag.ErrHelp):
		// -h is a success.
	case errors.Is(err, errUsage):
		os.Exit(exitUsage)
	case err != nil:
		fmt.Fprintln(os.Stderr, "rexdiff:", err)
		os.Exit(1)
	}
}

const exitUsage = 2

const openTimeout = 10 * time.Second

// searchDepth covers workspace/group/repo.
const (
	searchDepth      = 3
	maxFindRepoDepth = 8
)

// errUsage means that the error and the usage are already on stderr.
var errUsage = errors.New("bad usage")

func usageError(err error) error {
	if errors.Is(err, flag.ErrHelp) {
		return err
	}
	return errUsage
}

const usage = `usage: rexdiff [flags] [repo]
       rexdiff install
       rexdiff uninstall

flags:
`

func run(ctx context.Context, env, args []string, stdout, stderr io.Writer) error {
	if len(args) > 0 {
		switch args[0] {
		case "install":
			bin, err := executablePath()
			if err != nil {
				return err
			}
			return install(ctx, env, bin, args[1:], stdout, stderr)
		case "uninstall":
			return uninstall(ctx, env, args[1:], stdout, stderr)
		}
	}
	f, err := parseFlags(args, env, stderr)
	if err != nil {
		return err
	}
	if f.version {
		fmt.Fprintln(stdout, cmp.Or(update.Version(version), "(devel)"))
		return nil
	}
	if f.check {
		return validate(f)
	}

	// Remove the resume variable, so that an editor does not inherit it.
	resumePath, env := takeResume(env)
	client, inRex := rex.New(env)
	log, closeLog, err := prepare(f)
	if err != nil {
		if inRex {
			tui.ShowError(ctx, env, err)
		}
		return err
	}
	closeLog = sync.OnceFunc(closeLog)
	defer closeLog()

	bin, binErr := executablePath()
	var repo *vcs.Repo
	closeRepo := func() {
		if repo != nil {
			_ = repo.Close()
			repo = nil
		}
	}
	defer closeRepo()

	dir, switchedName := cmp.Or(f.repo, "."), ""
	places := map[string]string{} // the state files of the repositories that the user can go back to
	defer func() {
		for _, file := range places {
			_ = os.Remove(file)
		}
	}()
	for {
		exit, err := tui.Run(ctx, env, client, func(ctx context.Context, pick tui.Pick) (tui.Options, error) {
			var err error
			var picked, notice string
			if switchedName != "" {
				openCtx, cancel := proc.WithTimeout(ctx, openTimeout, "open repository")
				repo, err = vcs.Open(openCtx, env, dir)
				cancel(nil)
				if err != nil {
					return tui.Options{}, fmt.Errorf("open %s: %w", dir, err)
				}
				picked = switchedName
			} else {
				repo, picked, notice, err = findRepo(ctx, env, dir, pick, resumePath != "", 0)
				if err != nil {
					return tui.Options{}, err
				}
			}
			if binErr == nil && inRex && switchedName == "" {
				notice = cmp.Or(migrateLua(ctx, env, bin), notice)
			}
			installer, _ := update.NewInstaller(env, bin, version) // nil if rexdiff cannot update itself
			return tui.Options{
				Repo:      repo,
				RepoName:  picked,
				Rex:       client,
				Notice:    notice,
				Installer: installer,
				Resume:    resumePath,
				Config:    f.config,
				Layout:    tui.Layout(f.layout),
				Scope:     tui.Scope(f.scope),
				Agent:     f.agent,
				Base:      f.base,
				Wrap:      f.wrap,
				Log:       log,
			}, nil
		})
		if err != nil {
			if switchedName != "" {
				fmt.Fprint(stdout, "\x1b[?1049l\x1b[?25h")
			}
			return err
		}
		if exit.SwitchRepo != "" {
			places[repo.Root()] = exit.Resume
			closeRepo()
			dir, switchedName, resumePath = exit.SwitchRepo, exit.SwitchName, places[exit.SwitchRepo]
			delete(places, exit.SwitchRepo)
			continue
		}
		if exit.Resume == "" {
			return nil
		}
		if binErr != nil || bin == "" {
			fmt.Fprint(stdout, "\x1b[?1049l\x1b[?25h")
			return fmt.Errorf("start the new rexdiff (your comments come back the next time): %w",
				cmp.Or(binErr, errors.New("unknown executable path")))
		}
		root := repo.Root()
		closeLog()
		closeRepo() // the deferred calls never run once the process is replaced
		// Give the new process the same repository, so that it does not ask again.
		return restart(env, bin, slices.Concat(f.args, []string{root}), exit.Resume, stdout)
	}
}

func validate(f flags) error {
	if err := tui.ValidateFlags(tui.Layout(f.layout), tui.Scope(f.scope)); err != nil {
		return err
	}
	return tui.ValidateConfig(f.config)
}

func prepare(f flags) (log *slog.Logger, closeLog func(), err error) {
	if err := validate(f); err != nil {
		return nil, nil, err
	}
	return openLog(f.logPath)
}

// findRepo opens the repository that contains dir. If there is none, it
// opens the one below dir, or lets the user pick one of several. It also
// asks if submodules have changes, unless rexdiff resumes after an update or
// the environment sets GIT_DIR. picked is the row of the list, or "" if dir is
// in the repository. The notice says what it could not find out.
func findRepo(ctx context.Context, env []string, dir string, pick tui.Pick, resumes bool, depth int) (repo *vcs.Repo, picked, notice string, err error) {
	if depth > maxFindRepoDepth {
		return nil, "", "", fmt.Errorf("open %s: repository nesting too deep", dir)
	}
	openCtx, cancel := proc.WithTimeout(ctx, openTimeout, "open repository")
	repo, err = vcs.Open(openCtx, env, dir)
	cancel(nil)
	// GIT_DIR, which git sets for an alias in a linked worktree, would apply
	// in the submodules too.
	if err == nil && (resumes || proc.Getenv(env, "GIT_DIR") != "") {
		return repo, "", "", nil
	}
	if err == nil {
		return pickSubmodule(ctx, env, repo, pick, depth)
	}
	if !errors.Is(err, vcs.ErrNoWorkTree) {
		return nil, "", "", fmt.Errorf("open %s: %w", dir, err)
	}

	// The error below must name the directory, and "." does not.
	if dir, err = filepath.Abs(dir); err != nil {
		return nil, "", "", err
	}
	searchCtx, cancel := proc.WithTimeout(ctx, openTimeout, "repository search")
	repos, err := vcs.FindRepos(searchCtx, dir, searchDepth)
	cancel(nil)
	if err != nil {
		return nil, "", "", fmt.Errorf("find repositories in %s: %w", dir, err)
	}
	if len(repos) == 0 {
		return nil, "", "", fmt.Errorf("no git repository to review in %s or up to %d levels below it", dir, searchDepth)
	}

	picked = repos[0]
	if len(repos) > 1 {
		if picked, err = pick("repository to review", repos); err != nil {
			return nil, "", "", err
		}
	}
	// A bare repository can have its worktrees below it, so search again.
	repo, below, notice, err := findRepo(ctx, env, filepath.Join(dir, picked), pick, resumes, depth+1)
	return repo, cmp.Or(below, picked), notice, err
}

// pickSubmodule returns repo if no submodule has uncommitted changes or unsent
// comments. Else it lets the user pick repo or one of those submodules.
func pickSubmodule(ctx context.Context, env []string, repo *vcs.Repo, pick tui.Pick, depth int) (_ *vcs.Repo, picked, notice string, _ error) {
	statusCtx, cancel := proc.WithTimeout(ctx, openTimeout, "submodule status")
	subs, err := repo.ChangedSubmodules(statusCtx)
	all, _ := repo.Submodules(statusCtx)
	for _, s := range all {
		if !slices.Contains(subs, s.Path) && review.HasUnsent(s.StateDir) {
			subs = append(subs, s.Path)
		}
	}
	cancel(nil)
	if err != nil {
		notice = "check of the submodules failed: " + err.Error()
	}
	if len(subs) == 0 {
		return repo, "", notice, nil
	}

	parent, root := filepath.Dir(repo.Root()), filepath.Base(repo.Root())
	names := []string{root}
	for _, s := range subs {
		names = append(names, filepath.Join(root, s))
	}
	picked, err = pick("changes in submodules: what to review", names)
	if err == nil && picked == root {
		return repo, picked, "", nil
	}
	_ = repo.Close()
	if err != nil {
		return nil, "", "", err
	}
	// The submodule can have submodules with changes too.
	sub, below, notice, err := findRepo(ctx, env, filepath.Join(parent, picked), pick, false, depth+1)
	return sub, cmp.Or(below, picked), notice, err
}

func restart(env []string, bin string, args []string, resume string, stdout io.Writer) error {
	env = slices.Concat(env, []string{resumeEnv + "=" + resume})
	err := syscall.Exec(bin, slices.Concat([]string{bin}, args), env)
	// tui.Run leaves the alternate screen on for the new process. Switch
	// back and show the cursor.
	fmt.Fprint(stdout, "\x1b[?1049l\x1b[?25h")
	return fmt.Errorf("start the new rexdiff (your comments come back the next time): %w", err)
}

// resumeEnv is not a flag, so that the user's arguments stay the same.
const resumeEnv = "REXDIFF_RESUME"

func takeResume(env []string) (path string, rest []string) {
	path = proc.Getenv(env, resumeEnv)
	isResume := func(kv string) bool { return strings.HasPrefix(kv, resumeEnv+"=") }
	return path, slices.DeleteFunc(slices.Clone(env), isResume)
}

// version is set by GoReleaser.
var version string

type flags struct {
	layout  string
	scope   string
	wrap    bool
	base    string
	agent   string
	logPath string
	config  string // JSON
	check   bool
	version bool
	repo    string
	args    []string // all the arguments before repo
}

func parseFlags(args, env []string, stderr io.Writer) (flags, error) {
	var f flags
	fs := flag.NewFlagSet("rexdiff", flag.ContinueOnError)
	fs.SetOutput(stderr)
	// The caller validates the layout and scope values.
	fs.StringVar(&f.layout, "layout", "", "diff layout: unified (top to bottom) or split (side by side)")
	fs.StringVar(&f.scope, "scope", "", "start scope: uncommitted, branch, or last-turn")
	// A string flag lets "-wrap off" work. A boolean flag needs
	// "-wrap=false".
	wrap := fs.String("wrap", "on", "wrap of long lines: on or off (the key w toggles it)")
	fs.StringVar(&f.base, "base", "", "base for the branch scope (default: the picked base, else the repo's default branch)")
	fs.StringVar(&f.agent, "agent", proc.Getenv(env, "REXDIFF_AGENT"), "Rex block (ID or label) of the agent beside this pane")
	fs.StringVar(&f.logPath, "log", proc.Getenv(env, "REXDIFF_LOG"), "file for a debug log")
	fs.StringVar(&f.config, "config", "", "settings as JSON (the Rex action gives them from rexdiff.lua)")
	fs.BoolVar(&f.check, "check", false, "settings check only: check -config, then exit")
	fs.BoolVar(&f.version, "version", false, "version only: print it, then exit")
	fs.Usage = func() {
		fmt.Fprint(stderr, usage)
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return flags{}, usageError(err)
	}
	if fs.NArg() > 1 {
		fmt.Fprintf(stderr, "unknown argument %q (flags go before the repo)\n", fs.Arg(1))
		fs.Usage()
		return flags{}, errUsage
	}
	if *wrap != "on" && *wrap != "off" {
		return flags{}, fmt.Errorf("invalid value for -wrap: expected one of on, off, not %q", *wrap)
	}
	f.wrap, f.repo = *wrap == "on", fs.Arg(0)
	f.args = args[:len(args)-fs.NArg()]
	return f, nil
}

// openLog makes a new file private, because the log names files and agents.
// O_NONBLOCK makes a FIFO with no reader fail and not block.
func openLog(path string) (*slog.Logger, func(), error) {
	if path == "" {
		return slog.New(slog.DiscardHandler), func() {}, nil
	}
	flags := os.O_APPEND | os.O_CREATE | os.O_WRONLY | syscall.O_NONBLOCK
	f, err := os.OpenFile(path, flags, 0o600)
	if pe, ok := errors.AsType[*os.PathError](err); ok {
		err = pe.Err // the path is in the message already
	}
	if errors.Is(err, syscall.ENXIO) {
		err = errors.New("the FIFO has no reader, start one first")
	}
	if err != nil {
		return nil, nil, fmt.Errorf("open log %s: %w", path, err)
	}
	h := slog.NewTextHandler(f, &slog.HandlerOptions{Level: slog.LevelDebug})
	return slog.New(h), func() { _ = f.Close() }, nil
}
