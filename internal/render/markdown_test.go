package render_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/rednafi/rexdiff/internal/render"
)

// nested returns a list of depth items, each in the one before it.
func nested(marker string, depth int) string {
	var b strings.Builder
	for d := range depth {
		fmt.Fprintf(&b, "%s%s item %d\n", strings.Repeat(" ", d*(len(marker)+1)), marker, d)
	}
	return b.String()
}

// TestMarkdownLimits renders a block between a heading and a last line. Glamour would
// freeze on some of these blocks, so they show as their source, and the rest renders.
func TestMarkdownLimits(t *testing.T) {
	t.Parallel()
	const tooDeep, tooBig = "nested too deeply", "block too large"
	fence := "```\n" + strings.Repeat(" ", 26) + "code 26\n" + strings.Repeat(" ", 40) + "code 40\n```\n"
	for _, tt := range []struct {
		name, block, note string // note is "" for a block that renders
		shows, hides      string
	}{
		{"ordered list 12 deep", nested("1.", 12), "", "item 11", ""},
		{"bullet list 12 deep", nested("-", 12), "", "item 11", "- item"},
		{"quote 12 deep", strings.Repeat("> ", 12) + "deep\n", "", "deep", "> >"},
		{"indented fenced code", fence, "", "code 40", "```"},
		{"fenced code in a list", "- item\n\n  " + strings.ReplaceAll(fence, "\n", "\n  "), "", "code 40", "```"},
		{"indented code", "    code\n" + strings.Repeat(" ", 34) + "code 30\n", "", "code 30", ""},
		// Within a quote, a deep quote is code inside the fence.
		{"quote in a fence in a quote", "> ```\n" + strings.Repeat("> ", 50) + "x\n", "", "> > >", ""},
		{"link to a definition", "See [the docs][Docs].\n\n[docs]: https://example.com/docs\n", "", "https://example.com/docs", "[docs]:"},
		{"long definition", "See [d].\n\n[d]: https://example.com/" + strings.Repeat("a", 5000) + "\n", "", "See [d].", "aaaa"},
		{"many references", strings.Repeat("See [d]. ", 2000) + "\n\n[d]: https://example.com/" + strings.Repeat("a", 500) + "\n", "", "See [d].", "aaaa"},

		{"ordered list 13 deep", nested("1.", 13), tooDeep, "1. item 12", ""},
		{"list 300 deep", strings.Repeat("- ", 300) + "deep\n", tooDeep, "- - -", ""},
		{"quote 13 deep", strings.Repeat("> ", 13) + "deep\n", tooDeep, "> > >", ""},
		{"quote 100 deep", strings.Repeat("> ", 100) + "deep\n", tooDeep, "> > >", ""},
		{"mixed", strings.Repeat("> - 1. ", 30) + "deep\n", tooDeep, "> - 1. > - 1.", ""},
		// A list item ends the code block of the item above.
		{"list after an unclosed fence", "- ```\n" + nested("-", 13), tooDeep, "- item 12", ""},
		{"long table", "| a | b |\n|---|---|\n" + strings.Repeat("| *x* | y |\n", 7000), tooBig, "| *x* | y |", ""},
	} {
		for _, width := range []int{40, 300} {
			text := "# Title\n\n" + tt.block + "\nAfter the *end*.\n"
			rows := render.File("a.md", text, render.Options{Width: width}).Rows
			res := render.MarkdownDiff(text, text, rows, render.MarkdownOptions{Width: width, Cache: new(render.MarkdownCache)})
			got := ansi.Strip(strings.Join(res.Lines, "\n"))
			if strings.Contains(got, "# Title") || !strings.Contains(got, "After the end.") {
				t.Errorf("%s: the text around the block shows as source", tt.name)
			}
			if !strings.Contains(got, tt.shows) || tt.hides != "" && strings.Contains(got, tt.hides) {
				t.Errorf("%s: want %q and not %q. It shows:\n%.2000s", tt.name, tt.shows, tt.hides, got)
			}
			if tt.note == "" && strings.Contains(got, "source below") || !strings.Contains(got, tt.note) {
				t.Errorf("%s: want the note %q. It shows:\n%.2000s", tt.name, tt.note, got)
			}
		}
	}
}

// TestFrontMatterAndFootnote has blocks that are not what they look like to a renderer.
func TestFrontMatterAndFootnote(t *testing.T) {
	t.Parallel()
	const text = "---\ntitle: x\n\ntags: y\n---\n\nText[^1] here.\n\n[^1]: The note.\n"
	rows := render.File("a.md", text, render.Options{Width: 80}).Rows
	res := render.MarkdownDiff(text, text, rows, render.MarkdownOptions{Width: 80, Cache: new(render.MarkdownCache)})
	got := ansi.Strip(strings.Join(res.Lines, "\n"))
	for _, want := range []string{"title: x", "tags: y", "Text[^1] here.", "The note."} {
		if strings.Count(got, want) != 1 {
			t.Errorf("want %q one time. It shows:\n%s", want, got)
		}
	}
	if strings.Contains(got, "---") || strings.Contains(got, "## title") {
		t.Errorf("the front matter shows as a rule or a heading:\n%s", got)
	}
}

// TestMarkdownFileLimits has files that would take seconds to render.
func TestMarkdownFileLimits(t *testing.T) {
	t.Parallel()
	var refs strings.Builder // each of them gets the text of its definition
	for i := range 3000 {
		fmt.Fprintf(&refs, "[d%d]\n\n", i%3)
	}
	for i := range 3 {
		fmt.Fprintf(&refs, "[d%d]: https://example.com/%s\n", i, strings.Repeat("a", 1900))
	}
	for name, text := range map[string]string{
		"600 KB":          strings.Repeat("Some *text* in a paragraph.\n\n", 20000),
		"many references": refs.String(),
	} {
		if render.RenderableMarkdown(text, new(render.MarkdownCache)) {
			t.Errorf("%s: the file renders", name)
		}
	}
}

// TestPRLimits has texts of a pull request that would freeze the PR tab. They show as
// source, but without the characters that change the terminal.
func TestPRLimits(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct{ text, note string }{
		"deep quote": {strings.Repeat("> ", 100) + "deep\x1b]52;c;aGk=\a", "text nested too deeply to render"},
		"deep list":  {strings.Repeat("- ", 300) + "deep", "text nested too deeply to render"},
		"references": {
			strings.Repeat("[d] ", 2000) + "\n\n[d]: https://example.com/" + strings.Repeat("a", 5000),
			"text too large to render",
		},
		"details": {strings.Repeat("<details><summary>", 3600), ""},
	} {
		res := render.PRDetails(tt.text, nil, render.MaxMarkdownWork, render.MarkdownOptions{Width: 80, Cache: new(render.MarkdownCache)})
		if got := strings.Join(res.Lines, "\n"); !strings.Contains(got, tt.note) || strings.Contains(got, "<details>") || strings.Contains(got, "\a") {
			t.Errorf("%s: want the note %q, and no tags or controls. It shows:\n%.2000q", name, tt.note, got)
		}
	}
}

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
