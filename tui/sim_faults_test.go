package tui

// Fault injection. Each fault breaks one thing in the middle of the same
// piece of work: git, the disk or rex. Two kinds of rules must hold:
//
//   - Safety, also while the fault lasts: the list agrees with git or the
//     screen says that something is wrong, no text of the user is lost, and
//     rexdiff changes no file of the user.
//   - Liveness: after the fault ends, rexdiff recovers by itself. In 90
//     seconds, the list agrees with git in each scope.
//
// The properties of sim_props_test.go check both. A hang takes no real time,
// because the clock is fake.

import (
	"fmt"
	"testing"
)

// starts and ends are scripts.
var faults = []struct{ name, starts, ends string }{
	{"git dies", "git dies", "git ok"},
	{"git is slow", "git slow", "git ok"},
	{"git hangs", "git hangs", "git ok"},
	{"git dies and leaves a lock", "git dies-with-lock", "git ok"},
	{"git add fails", "git fails add", "git ok"},
	{"the output of git cat-file is cut", "git cut cat-file", "git ok"},
	{"git fails while rexdiff starts", "git fails\nrestart", "git ok"},

	{"the disk is full", "git full", "git ok"},
	{"the objects are read-only", "sh chmod 555 .git/objects", "sh chmod 755 .git/objects"},
	{"a file is unreadable", "sh echo x >long.txt; chmod 0 long.txt", "sh chmod 644 long.txt"},
	{"the index is damaged", "sh cp .git/index ../good; echo x >.git/index", "sh mv ../good .git/index"},
	{"HEAD is damaged", "sh cp .git/HEAD ../good; echo x >.git/HEAD", "sh mv ../good .git/HEAD"},
	{"git gc removes the objects of the diff", "sh git gc -q --prune=now", ""},
	{".git is gone, inside another repository", "sh git init -q .. && mv .git ../gone", "sh mv ../gone .git; rm -rf ../.git"},
	{"the repository is gone", "sh mv ../repo ../gone", "sh mv gone repo"},
	{"the temporary directory is read-only", "sh rm -rf ../tmp/*; chmod 555 ../tmp", "sh chmod 755 ../tmp"},
	{"the state directory is read-only", "sh mkdir -p .git/rexdiff; chmod 555 .git/rexdiff\nrestart", "sh chmod 755 .git/rexdiff"},
	{"rexdiff is killed", "settle\nrestart\nsettle\ncrash", ""},

	{"rex fails", "rex fails\nkey s", "rex ok"},
	{"rex cannot paste", "rex fails block.event\nkey s", "rex ok"},
}

const faultyWork = `
	settle
	key ] c
	text "one"
	key enter j c
	text "two"
	fault starts
	key enter
	%s
	write b.go "package a\n\nvar B = 1\n"
	settle 30
	agent working
	settle 10
	write turn.go "package a\n"
	settle 10
	agent idle
	settle 10
	%s
	fault ends
	write a.go "package a\n\nfunc A() {}\n"
	settle 90
	key b
	settle
	key t
	settle
	key u
	settle
	restart
	settle`

func TestFaults(t *testing.T) {
	t.Parallel()
	for _, f := range faults {
		t.Run(f.name, func(t *testing.T) {
			t.Parallel()
			script := steps(fmt.Sprintf(faultyWork, f.starts, f.ends))
			err := simRun(t, func(s *sim) error { return s.play(script) })
			if err != nil {
				err = fmt.Errorf("%w\nThe script, for simCases:\n%s", err, indent(script))
			}
			checkKnown(t, "fault "+f.name, err)
		})
	}
}
