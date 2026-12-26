package tui

// Fault injection. Each fault breaks one thing in the middle of some work: git,
// the disk or rex. Two kinds of rules must hold, and the properties of
// sim_props_test.go check both:
//
//   - While the fault lasts, nothing gets worse. The list agrees with git or
//     the screen says that something is wrong, no text of the user is lost, and
//     rexdiff changes no file of the user.
//   - After the fault, rexdiff recovers by itself. In 90 seconds, the list
//     agrees with git in each scope.
//
// A normal run plays each fault once, with the same work. With SIM_SEEDS=5, it
// also plays 5 random scripts for each fault.

import (
	"fmt"
	"slices"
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

// faultyWork has the fault in its middle, at the first and the second %s.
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
			if err := simRun(t, func(s *sim) error { return s.play(script) }); err != nil {
				t.Errorf("%v\nThe script, for simCases:\n%s", err, indent(script))
			}
		})
		first := envInt("SIM_BASE", 1)
		for seed := first; seed < first+envInt("SIM_SEEDS", 0); seed++ {
			t.Run(fmt.Sprintf("%s, seed %d", f.name, seed), func(t *testing.T) {
				t.Parallel()
				random := randomSteps(uint64(seed), 3*faultySteps) //nolint:gosec // a seed
				script := slices.Concat(
					random[:faultySteps],
					steps("fault starts\n"+f.starts),
					random[faultySteps:2*faultySteps],
					steps(f.ends+"\nfault ends\nfs readable 0\nsettle 90"),
					random[2*faultySteps:],
				)
				playToEnd(t, script)
			})
		}
	}
}

// faultySteps is how many random steps come before, during and after a fault.
const faultySteps = 40
