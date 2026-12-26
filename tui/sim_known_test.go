package tui

// known has the checks that fail today, with the problem that each one shows.
// It is a list of work, not of exceptions:
//
//   - A case, a fault or fast keys in it must fail. When it passes, the test
//     asks you to remove its line, and from then on it guards the fix.
//   - A property in it is off in TestSim and TestFaults. Remove its line when
//     its last problem is fixed.
var known = map[string]string{
	"case a wider list, then a narrow pane": "a11-N2",
}
