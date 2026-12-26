package test

import (
	"os"
	"testing"
)

// known has the tests that fail until the problem on the right is fixed. The
// fix removes the line. KNOWN=1 runs them too.
var known = map[string]string{
	"TestCrash":       "K17, K18: comments are saved only at the end",
	"TestCrashAction": "K17: comments are saved only at the end",
}

func skipKnown(t *testing.T) {
	t.Helper()
	if why := known[t.Name()]; why != "" && os.Getenv("KNOWN") == "" {
		t.Skip("known: " + why)
	}
}
