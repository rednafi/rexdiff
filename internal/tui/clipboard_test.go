package tui

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/rednafi/rexdiff/internal/testgit"
)

func fakeClipboardTool(t *testing.T, name, script string) (string, []string) {
	t.Helper()
	dir := t.TempDir()
	testgit.Script(t, dir, name, script)
	return dir, []string{"PATH=" + dir}
}

func TestClipboardWrite(t *testing.T) {
	t.Parallel()
	tests := []struct{ name, want string }{
		{"pbcopy", "hi\n"},
		{"wl-copy", "hi\n"},
		{"xclip", "-selection|clipboard|hi\n"},
		{"xsel", "--clipboard|--input|hi\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir, env := fakeClipboardTool(t, tt.name, `{ for a; do printf '%s|' "$a"; done; /bin/cat; } > "${0%/*}/out"`+"\n")
			if err := writeClipboard(t.Context(), env, "hi\n"); err != nil {
				t.Fatalf("writeClipboard: %v", err)
			}
			got, err := os.ReadFile(filepath.Join(dir, "out"))
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tt.want {
				t.Errorf("writeClipboard(hi) with %s: output = %q, want %q",
					tt.name, got, tt.want)
			}
		})
	}
}

func TestClipboardWriteFails(t *testing.T) {
	t.Parallel()
	for _, env := range [][]string{nil, {"PATH=" + t.TempDir()}} {
		if err := writeClipboard(t.Context(), env, "x"); !errors.Is(err, errNoClipboardTool) {
			t.Errorf("no tool in %q: writeClipboard = %v, want errNoClipboardTool", env, err)
		}
	}
	_, env := fakeClipboardTool(t, "pbcopy", "exit 1\n")
	err := writeClipboard(t.Context(), env, "x")
	if err == nil || errors.Is(err, errNoClipboardTool) {
		t.Errorf("pbcopy exits 1: writeClipboard = %v, want an error that is not errNoClipboardTool", err)
	}
}
