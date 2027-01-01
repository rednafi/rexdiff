package test

import (
	"archive/tar"
	"bytes"
	"cmp"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"hash/fnv"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"testing/fstest"

	"github.com/rednafi/rexdiff/internal/testgit"
)

// release returns the URL of the latest release on a fake GitHub server.
// If tampered, the checksum does not match the archive.
func release(t *testing.T, tag, bin string, tampered bool) string {
	t.Helper()
	binData, err := os.ReadFile(bin)
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	// Under the race detector, rexdiff needs seconds to unpack a compressed
	// archive. That is too near to waitTime on a busy machine.
	gz, err := gzip.NewWriterLevel(&b, gzip.NoCompression)
	if err != nil {
		t.Fatal(err)
	}
	tw := tar.NewWriter(gz)
	hdr := &tar.Header{Name: "rexdiff", Mode: 0o755, Size: int64(len(binData)), Typeflag: tar.TypeReg}
	if err := tw.WriteHeader(hdr); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(binData); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	name := "rexdiff-" + tag + "-" + runtime.GOOS + "-" + runtime.GOARCH + ".tar.gz"
	archive := b.Bytes()
	sum := sha256.Sum256(archive)
	if tampered {
		sum[0]++
	}
	files := fstest.MapFS{
		name:             {Data: archive},
		"sha256sums.txt": {Data: []byte(hex.EncodeToString(sum[:]) + "  " + name + "\n")},
	}
	srv := httptest.NewServer(http.FileServerFS(files))
	t.Cleanup(srv.Close)
	files["latest"] = &fstest.MapFile{Data: []byte(`{"tag_name": "` + tag + `", "assets": [` +
		`{"name": "` + name + `", "browser_download_url": "` + srv.URL + "/" + name + `"},` +
		`{"name": "sha256sums.txt", "browser_download_url": "` + srv.URL + `/sha256sums.txt"}]}`)}
	return srv.URL + "/latest"
}

// TestUpdate also checks that the new rexdiff opens the picked repository
// and does not ask again.
func TestUpdate(t *testing.T) {
	t.Parallel()
	var next string
	var nextErr error
	var wg sync.WaitGroup
	nextDir := t.TempDir()
	wg.Go(func() { next, nextErr = build(t.Context(), nextDir, "0.2.0") })
	bin, err := build(t.Context(), t.TempDir(), "0.1.0")
	wg.Wait()
	if err = cmp.Or(err, nextErr); err != nil {
		t.Fatal(err)
	}
	latest := release(t, "v0.2.0", next, false)
	ws := newWorkspace(t)
	addSubmodule(t, filepath.Join(ws, "svc-a"))
	tmp := t.TempDir()
	tm := launch(t, ws, opts{args: []string{ws}, bin: bin, env: []string{"REXDIFF_LATEST_URL=" + latest, "TMPDIR=" + tmp}})
	tm.waitFor("▶ group/svc-b")
	tm.keys("down", "enter")
	tm.waitFor("▶ svc-a", "svc-a/libs/lib")
	tm.keys("enter")
	tm.waitFor("rexdiff v0.2.0 is out: press U or click here to update")
	comment(tm, "hi")
	tm.keys("c", "o", "o", "p", "s")
	tm.waitFor("│ oops")
	tm.keys("esc")
	tm.waitFor("not saved")
	tm.keys("U")
	// The old rexdiff shows the release in the place of the number of
	// comments. The new one is the latest version, so it shows the number.
	tm.waitFor("svc-a ▾  1 Changes", "💬 hi", "picked.txt", "● 1 unsent comment")
	out, err := exec.CommandContext(t.Context(), bin, "-version").Output()
	if got := strings.TrimSpace(string(out)); err != nil || got != "v0.2.0" {
		t.Errorf("rexdiff -version = %q (%v), want v0.2.0", got, err)
	}
	if left, _ := filepath.Glob(filepath.Join(tmp, "rexdiff-state-*")); len(left) > 0 {
		t.Errorf("the update leaves %q, want nothing", left)
	}
	tm.keys("]", "c", "up")
	tm.waitFor("│ oops")
}

// TestUpdateBadChecksum checks that rexdiff keeps running. The tests of
// update check that the binary stays the same.
func TestUpdateBadChecksum(t *testing.T) {
	t.Parallel()
	bin, err := build(t.Context(), t.TempDir(), "0.1.0")
	if err != nil {
		t.Fatal(err)
	}
	latest := release(t, "v0.2.0", bin, true)
	tm := start(t, newRepo(t), opts{bin: bin, env: []string{"REXDIFF_LATEST_URL=" + latest}})
	tm.waitFor("rexdiff v0.2.0 is out")
	tm.click("? all keys", 1) // only a click on the text of the update starts it
	tm.waitFor("Keys & actions")
	tm.keys("?")
	tm.keys("2")
	if s := tm.waitFor("Files (6)"); !strings.Contains(s, "rexdiff v0.2.0 is out") {
		t.Errorf("a click on a key hint starts the update. The screen shows:\n%s", s)
	}
	tm.keys("1")
	tm.click("click here to update", 1)
	tm.waitFor("update failed", "does not match its checksum")
	tm.keys("2")
	tm.waitFor("Files (6)")
}

// TestBrewOutlivesRexdiff closes the terminal while brew installs the new version.
// A brew that stops halfway can leave no rexdiff at all.
func TestBrewOutlivesRexdiff(t *testing.T) {
	t.Parallel()
	prefix := t.TempDir()
	cask, binDir := filepath.Join(prefix, "Caskroom", "rexdiff", "0.1.0"), filepath.Join(prefix, "bin")
	for _, dir := range []string{cask, binDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	real, err := build(t.Context(), cask, "0.1.0")
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(binDir, "rexdiff")
	if err := os.Symlink(real, bin); err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(prefix, "log")
	testgit.Script(t, binDir, "brew", `cd "${0%/*}/.."
echo "$1" >>log
[ "$1" = upgrade ] || exit 0
until [ -e closed ]; do /bin/sleep 0.05; done
echo moving the files
echo moving more files
echo installed >>log
`)
	logs := func(want string) {
		t.Helper()
		poll(t, func() bool { return read(t, log) == want }, func() string { return "brew did " + read(t, log) })
	}
	write(t, log, "")
	latest := release(t, "v0.2.0", real, false)
	tm := start(t, newRepo(t), opts{bin: bin, env: []string{"REXDIFF_LATEST_URL=" + latest}})
	tm.waitFor("rexdiff v0.2.0 is out")
	tm.keys("U")
	logs("update\nupgrade\n")
	tm.kill()
	write(t, filepath.Join(prefix, "closed"), "")
	logs("update\nupgrade\ninstalled\n")
}

func headState(t *testing.T, xoff int, hidden, focus bool, comment string) string {
	t.Helper()
	h := fnv.New64a()
	_, _ = h.Write([]byte(numbered("line", 1, 40))) // the committed content of long.txt; Write on a hash.Hash never fails
	state := fmt.Sprintf(`{"tab": 0, "scope": "uncommitted", "base": "", "from": "", "to": "",
		"turn": null, "change_path": "long.txt", "file_path": "",
		"changes": {"cur": 3, "top": 0, "xoff": %d}, "viewer": {"cur": 0, "top": 0, "xoff": 0},
		"pr": {"cur": 0, "top": 0, "xoff": 0}, "split": false, "wrap": false, "rendered": false,
		"list_pos": "left", "list_hidden": %t, "focus_list": %t, "list_w": 50,
		"folds": {"long.txt": {"old": %d, "ranges": [[20, 20]]}},
		"comments": {"last": 1, "items": [{"id": 1, "path": "long.txt", "side": 1,
			"start": 20, "end": 20, "text": %q, "in_diff": true, "rev": "",
			"code": ["line 20"], "snippet": null}]},
		"last_sent": "", "beside": ""}`, xoff, hidden, focus, h.Sum64(), comment)
	path := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(path, []byte(state), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestResumeState(t *testing.T) {
	t.Parallel()
	t.Run("shown", func(t *testing.T) {
		t.Parallel()
		path := headState(t, 0, false, true, "kept")
		tm := start(t, newRepo(t), opts{width: 160, env: []string{"REXDIFF_RESUME=" + path}})
		s := tm.waitFor("long.txt  +2 -2", "line 20", "💬 kept", "●1")
		if strings.Contains(s, "unmodified lines") {
			t.Errorf("the fold of the state is not expanded. The screen shows:\n%s", s)
		}
		if c := column(s, "Changes (2)"); c < 0 || c > 5 {
			t.Errorf("the file list starts at column %d, want it at the left", c)
		}
		if ls := lines(s, "M a.go"); len(ls) == 0 || column(ls[0], "│") < 48 || column(ls[0], "│") > 52 {
			t.Errorf("the file list rows %q, want a width of 50", ls)
		}
		tm.waitCursor("line 2") // row 3, after the header and the first change
		tm.keys("k")
		tm.waitFor("a.go  +2 -1")
	})
	t.Run("scrolled and hidden", func(t *testing.T) {
		t.Parallel()
		path := headState(t, 3, true, false, "kept")
		repo := newRepo(t)
		wide := strings.Repeat("x", 200) // lines that fit do not scroll
		testgit.WriteFile(t, repo, "long.txt", "first\n"+numbered("line", 2, 39)+wide+"\n")
		tm := start(t, repo, opts{width: 160, env: []string{"REXDIFF_RESUME=" + path}})
		s := tm.waitFor("long.txt  +2 -2", "e 20", "💬 kept")
		if hasAny(s, "Changes (2)", "line 20") {
			t.Errorf("the file list shows, or the lines do not scroll sideways. The screen shows:\n%s", s)
		}
	})
}
