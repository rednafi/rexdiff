package render_test

import (
	"strings"
	"testing"
	"unicode"

	"github.com/charmbracelet/x/ansi"

	"github.com/rednafi/rexdiff/internal/render"
)

func TestPRDetailsBudgetZeroEmpty(t *testing.T) {
	t.Parallel()
	var cache render.MarkdownCache
	opts := render.MarkdownOptions{Width: 80, Dark: true, Cache: &cache}
	res := render.PRDetails("", nil, 0, opts)
	joined := ansi.Strip(strings.Join(res.Lines, "\n"))
	if strings.Contains(joined, "too large") {
		t.Errorf("PRDetails(\"\", budget=0) = %q, want no too-large fallback", joined)
	}
	if res.Work != 0 || res.Cut {
		t.Errorf("PRDetails(\"\", budget=0) Work=%d Cut=%v, want 0, false", res.Work, res.Cut)
	}
}

func TestPRDetailsFallbackSanitizes(t *testing.T) {
	t.Parallel()
	var cache render.MarkdownCache
	opts := render.MarkdownOptions{Width: 80, Dark: true, Cache: &cache}
	// Budget -1 forces source fallback; control chars must be stripped.
	res := render.PRDetails("hello\x1b]52;c;aGk=\x07world\n", nil, -1, opts)
	joined := ansi.Strip(strings.Join(res.Lines, "\n"))
	if !strings.Contains(joined, "too large") {
		t.Errorf("PRDetails(budget=-1) = %q, want too-large note", joined)
	}
	for _, l := range res.Lines {
		plain := ansi.Strip(l)
		if strings.ContainsFunc(plain, func(r rune) bool { return r != '\t' && unicode.IsControl(r) }) {
			t.Errorf("PRDetails fallback line %q contains control characters", l)
		}
	}
}

func TestPRDetailsToggleCallback(t *testing.T) {
	t.Parallel()
	src := "Intro\n<details><summary>One</summary>\nSecretA\n</details>\n<details open><summary>Two</summary>\nSecretB\n</details>\n"
	var cache render.MarkdownCache
	opts := render.MarkdownOptions{Width: 80, Dark: true, Cache: &cache}

	// Default respects HTML open attribute.
	res := render.PRDetails(src, nil, render.MaxMarkdownWork, opts)
	if len(res.Summaries) != 2 {
		t.Fatalf("len(Summaries) = %d, want 2", len(res.Summaries))
	}
	if res.Summaries[0].Block != 0 || res.Summaries[0].Open {
		t.Errorf("summary[0] = %+v, want block 0 closed", res.Summaries[0])
	}
	if res.Summaries[1].Block != 1 || !res.Summaries[1].Open {
		t.Errorf("summary[1] = %+v, want block 1 open", res.Summaries[1])
	}
	text := ansi.Strip(strings.Join(res.Lines, "\n"))
	if strings.Contains(text, "SecretA") || !strings.Contains(text, "SecretB") {
		t.Errorf("default render = %q, want SecretB shown and SecretA hidden", text)
	}

	// Callback overrides open state.
	res2 := render.PRDetails(src, func(block int, _ bool) bool { return block == 0 }, render.MaxMarkdownWork, opts)
	text2 := ansi.Strip(strings.Join(res2.Lines, "\n"))
	if !strings.Contains(text2, "SecretA") || strings.Contains(text2, "SecretB") {
		t.Errorf("override render = %q, want SecretA shown and SecretB hidden", text2)
	}
}
