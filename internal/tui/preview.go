package tui

import (
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/rednafi/rexdiff/internal/render"
)

const searchPct = 50

type preview struct {
	path  string
	line  int // the line of the code match, or 0 for a file name match
	query string
	width int
	lines []string     // a single note, or nil
	file  *render.Diff // the file rendered with line numbers, or nil
	hit   int          // the index of the matching line, or -1
	top   int
	// height is the number of lines on the screen.
	height int
	// center is true until the first draw, which puts the match in the
	// middle.
	center bool
}

// searchLines puts row i of the list at line itemsY+i of the box.
func (m *model) searchLines(inner int) (lines []string, itemsY int) {
	ov := m.overlay
	lines = []string{ov.searchBand(inner)}
	// avail is the height left for the results and the preview, after the
	// box border, the input line, the preview rule, and the bottom hint bar.
	avail := max(m.h-4, 7) - 3
	results := shareOf(avail, searchPct)
	lines = append(lines, paneRule("results", inner))
	rows, start := m.overlayItems(inner, results-1)
	itemsY = len(lines) + 1 - start // + 1 for the top border
	lines = append(lines, rows[:min(len(rows), results-1)]...)
	for len(lines) < results+1 {
		lines = append(lines, "")
	}
	pv := m.searchPreview(inner)
	h := avail - results
	ov.search.previewY = len(lines) + 1 // + 1 for the top border
	if pv == nil {
		lines = append(lines, paneRule("preview", inner), truncate(dimStyle.Render("  no preview"), inner))
	} else {
		lines = append(lines, paneRule("preview · "+cutStart(pv.path, max(inner-13, 1)), inner)) // - 13 for the text around it
		lines = append(lines, pv.show(h)...)
	}
	for len(lines) < avail+2 {
		lines = append(lines, "")
	}
	return ov.addHint(lines, inner, m.pickerHint), itemsY
}

func shareOf(n, pct int) int {
	if n < 6 {
		return n / 2
	}
	return clamp(n*pct/100, 3, n-3)
}

func paneRule(label string, w int) string {
	label = " " + label + " "
	rest := max(w-lipgloss.Width(label)-1, 0)
	return truncate(dimStyle.Render("─")+label+dimStyle.Render(strings.Repeat("─", rest)), w)
}

func (ov *overlay) searchBand(inner int) string {
	chips, spans := ov.chips()
	fitInput(&ov.input, inner-lipgloss.Width(chips)-4)
	in := ov.input.View()
	pad := max(inner-lipgloss.Width(in)-lipgloss.Width(chips), 1)
	offset := lipgloss.Width(in) + pad
	for i := range spans {
		spans[i].x0 += offset
		spans[i].x1 += offset
	}
	band, spans := cutLine(in+strings.Repeat(" ", pad)+chips, spans, inner)
	ov.chipSpans = spans
	return band
}

// refreshPreview renders the preview of the search as soon as the cursor of the
// list moves. Then [model.Update] sees that its colors are still to come.
func (m *model) refreshPreview() {
	if ov := m.overlay; ov != nil && ov.kind == overlaySearch {
		m.searchPreview(m.overlayInner())
	}
}

func (m *model) searchPreview(width int) *preview {
	s := &m.overlay.search
	it := m.overlay.curItem()
	if it == nil || it.id == "" {
		s.preview = nil
		return nil
	}
	q := ""
	if it.line > 0 {
		q = m.overlay.input.Value()
	}
	pv := &preview{path: it.id, line: it.line, query: q, width: width, hit: -1, center: true}
	if old := s.preview; old != nil && old.path == pv.path && old.line == pv.line && old.query == q {
		if old.width == width {
			return old
		}
		pv.top, pv.center = old.top, old.center
	}
	content, err := m.repo.ReadFile(it.id)
	note := fileNote(err)
	switch {
	case note != "":
		pv.lines = []string{dimStyle.Render(note)}
	case err != nil || content == "":
		pv.lines = []string{dimStyle.Render("no preview")}
	default:
		o := render.Options{Width: width - 2, Cache: &m.cache} // - 2 for the match marker
		d := render.File(it.id, content, o)
		pv.file = d
		if it.line > 0 {
			pv.hit = slices.IndexFunc(d.Rows, func(r render.Row) bool {
				return r.New == it.line && !r.Continued
			})
		}
		if pv.hit >= 0 {
			// Start the lines where the match shows.
			at := searchIndex(render.SplitLines(content)[it.line-1], q)
			_, col := d.Locate(pv.hit, render.SideNew, at)
			o.ScrollX = scrollTo(col, ansi.StringWidth(q), 0, d.CodeWidth(render.SideNew))
			if o.ScrollX > 0 {
				pv.file = render.File(it.id, content, o)
			}
		}
	}
	s.preview = pv
	return pv
}

func (pv *preview) count() int {
	if pv.file != nil {
		return len(pv.file.Rows)
	}
	return len(pv.lines)
}

func (pv *preview) show(h int) []string {
	pv.height = h
	if pv.center {
		pv.top, pv.center = max(pv.hit-h/2, 0), false
	}
	n := pv.count()
	pv.top = clampTop(pv.top, n, h)
	var out []string
	for i := pv.top; i < n && len(out) < h; i++ {
		mark := "  "
		if i == pv.hit {
			mark = accentStyle.Render("▶ ")
		}
		if pv.file != nil {
			out = append(out, truncate(mark+pv.file.Line(i), pv.width))
		} else {
			out = append(out, truncate(mark+pv.lines[i], pv.width))
		}
	}
	return out
}

func (pv *preview) scroll(d int) {
	pv.center = false
	pv.top = clampTop(pv.top+d, pv.count(), max(pv.height, 1))
}
