package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/rednafi/rexdiff/internal/proc"
)

// errNoClipboardTool is returned when no clipboard tool is on PATH.
var errNoClipboardTool = errors.New("no clipboard tool is installed (pbcopy, wl-clipboard, xclip, or xsel)")

var clipboardTools = [][]string{
	{"pbcopy"},
	{"wl-copy"},
	{"xclip", "-selection", "clipboard"},
	{"xsel", "--clipboard", "--input"},
}

// writeClipboard pipes text into the first clipboard tool on the PATH in env.
func writeClipboard(ctx context.Context, env []string, text string) error {
	for _, t := range clipboardTools {
		cmd := proc.Command(ctx, env, t[0], t[1:]...)
		if cmd.Err != nil {
			continue
		}
		cmd.Stdin = strings.NewReader(text)
		// Do not capture stderr. xclip and wl-copy leave a background process
		// that keeps the pipe open.
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("%s: %w", t[0], proc.Error(ctx, t[0], err, nil))
		}
		return nil
	}
	return errNoClipboardTool
}
