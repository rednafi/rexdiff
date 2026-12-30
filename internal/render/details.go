package render

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/rednafi/rexdiff/internal/termtext"
)

// Limits on PR text, because a long or hostile body makes each poll slow.
// The Markdown block and file work limits also apply.
const (
	maxPRTextBytes = 16 << 10
	maxDetails     = 64
	maxPRCacheSize = 256
)

const (
	notePRTextTooBig  = "  text too large to render · source below"
	notePRTextTooDeep = "  text nested too deeply to render · source below"
)

const (
	arrowClosed = "▸"
	arrowOpen   = "▾"
)

// A summary line has a private character after its arrow. It holds the
// number of the block, so that the block is still known after glamour
// renders the line. There is one character for each of maxDetails blocks.
const firstSummaryMark = '\ue000'

var (
	detailsTagRE  = regexp.MustCompile(`(?i)<details[^>]*>|</details>`)
	detailsOpenRE = regexp.MustCompile(`(?i)\sopen[\s=/>]`)
	summaryRE     = regexp.MustCompile(`(?is)\A\s*<summary[^>]*>(.*?)</summary>`)
	summaryMarkRE = regexp.MustCompile(`([▸▾])([\x{e000}-\x{e03f}])`)
)

// SummaryMark records a rendered <details> summary line in [DetailsResult.Lines].
type SummaryMark struct {
	Line  int  // 0-based index in DetailsResult.Lines
	Block int  // 0-based <details> block index
	Open  bool // whether the block is expanded
}

// DetailsResult is the rendered output of [PRDetails].
type DetailsResult struct {
	Lines     []string
	Summaries []SummaryMark
	Cut       bool
	Work      int
}

// PRDetails renders a PR body or comment with collapsible <details> blocks.
// isOpen reports whether block should be expanded given its HTML open attribute.
// If budget is exceeded, PRDetails falls back to sanitized source lines.
func PRDetails(src string, isOpen func(block int, attrOpen bool) bool, budget int, opts MarkdownOptions) DetailsResult {
	cut := false
	if len(src) > maxPRTextBytes {
		src, cut = strings.ToValidUTF8(src[:maxPRTextBytes], ""), true
		if before, _, ok := strings.CutLast(src, "\n"); ok && before != "" {
			src = before
		}
	}
	md := renderDetails(src, isOpen)
	note, work := prTextNote(md)
	if note == "" && (budget < 0 || work > budget) {
		note = notePRTextTooBig
	}

	wrap := opts.Width - 4
	r := opts.Cache.renderer(opts.Dark, wrap)

	var out []string
	if note != "" {
		out = sourceLines(note, termtext.Plain(md), wrap)
		work = 0
	} else {
		var ok bool
		if opts.Cache != nil && r != nil && opts.Cache.r == r {
			out, ok = opts.Cache.pr[md]
		}
		if !ok {
			out = renderMarkdown(r, md).lines
			if opts.Cache != nil && r != nil && opts.Cache.r == r {
				if opts.Cache.pr == nil || len(opts.Cache.pr) >= maxPRCacheSize {
					opts.Cache.pr = map[string][]string{}
				}
				opts.Cache.pr[md] = out
			}
		}
	}

	res := DetailsResult{Cut: cut, Work: work}
	for _, l := range out {
		line, block, open, ok := cutSummaryMark(l)
		if ok {
			res.Summaries = append(res.Summaries, SummaryMark{
				Line:  len(res.Lines),
				Block: block,
				Open:  open,
			})
		}
		res.Lines = append(res.Lines, WrapLine(line, opts.Width)...)
	}
	return res
}

func prTextNote(src string) (note string, work int) {
	switch note, work := blockNote(src); note {
	case "":
		return "", work
	case noteBlockTooDeep:
		return notePRTextTooDeep, 0
	}
	return notePRTextTooBig, 0
}

// cutSummaryMark replaces the mark in a rendered line of text with a
// space. ok is false if the line has none.
func cutSummaryMark(l string) (line string, block int, open, ok bool) {
	at := summaryMarkRE.FindStringSubmatchIndex(l)
	if at == nil {
		return l, 0, false, false
	}
	mark, _ := utf8.DecodeRuneInString(l[at[4]:])
	block = int(mark - firstSummaryMark)
	open = l[at[2]:at[3]] == arrowOpen
	return l[:at[4]] + " " + l[at[5]:], block, open, true
}

// renderDetails replaces each <details> block with its summary line. A
// block must start with a <summary>. Tags that do not form a block stay as
// they are. So do the tags after the first maxDetails opening tags.
func renderDetails(src string, isOpen func(block int, attrOpen bool) bool) string {
	type block struct {
		n    int
		tag  string
		text strings.Builder
	}
	var open []*block
	var out strings.Builder
	emit := func(s string) {
		if len(open) == 0 {
			out.WriteString(s)
		} else {
			open[len(open)-1].text.WriteString(s)
		}
	}
	at, opened := 0, 0
	for _, t := range detailsTagRE.FindAllStringIndex(src, -1) {
		tag := src[t[0]:t[1]]
		closing := strings.HasPrefix(tag, "</")
		if !closing && opened == maxDetails {
			continue
		}
		emit(src[at:t[0]])
		at = t[1]
		if !closing {
			open = append(open, &block{n: opened, tag: tag})
			opened++
			continue
		}
		done := false
		for !done && len(open) > 0 {
			b := open[len(open)-1]
			open = open[:len(open)-1]
			text := b.text.String()
			if sub := summaryRE.FindStringSubmatchIndex(text); sub != nil {
				attrOpen := detailsOpenRE.MatchString(b.tag)
				shown := attrOpen
				if isOpen != nil {
					shown = isOpen(b.n, attrOpen)
				}
				emit(detailsLine(b.n, shown, text[sub[2]:sub[3]], text[sub[1]:]))
				done = true
			} else {
				emit(b.tag + text) // not a block, so its tag is text
			}
		}
		if !done {
			emit(tag)
		}
	}
	emit(src[at:])
	for _, b := range open { // blocks that are never closed are text
		out.WriteString(b.tag)
		out.WriteString(b.text.String())
	}
	return out.String()
}

func detailsLine(n int, open bool, summary, body string) string {
	summary = string(firstSummaryMark+rune(n)) + strings.Join(strings.Fields(summary), " ") //nolint:gosec // n < maxDetails (64)
	if open {
		return "\n\n" + arrowOpen + summary + "\n\n" + body + "\n\n"
	}
	return "\n\n" + arrowClosed + summary + "\n\n"
}
