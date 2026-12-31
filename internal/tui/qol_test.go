package tui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/rednafi/rexdiff/internal/review"
	"github.com/rednafi/rexdiff/internal/testgit"
	"github.com/rednafi/rexdiff/internal/update"
	"github.com/rednafi/rexdiff/internal/vcs"
)

func newTestModel(t *testing.T, w, h int) *model {
	t.Helper()
	m := newModel(t.Context(), nil, Options{Repo: &vcs.Repo{}}, config{})
	m.w, m.h = w, h
	m.changes.files = []changedFile{{
		Path:    "a.go",
		OldText: "package a\nfunc f() {}\n",
		NewText: "package a\nfunc f() { _ = 1 }\n",
	}}
	m.buildBothNavigators()
	m.renderChanges()
	return &m
}

func TestUnifiedOverlayWidthAndCentering(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, 160, 40)
	kinds := []overlayKind{
		overlayAgents, overlayBase, overlayCommits, overlayComments,
		overlaySearch, overlayGotoLine, overlayQuit, overlayRepos,
		overlaySubmodules, overlayHelp,
	}
	want := 0
	for _, k := range kinds {
		m.overlay = newOverlay(k, "Title")
		box, x, y, _ := m.overlayBox()
		bw, bh := lipgloss.Width(box), lipgloss.Height(box)
		if bw > overlayMaxWidth {
			t.Fatalf("overlay kind %d width = %d, want <= %d", k, bw, overlayMaxWidth)
		}
		if x < 0 {
			t.Fatalf("overlay kind %d x = %d, want >= 0", k, x)
		}
		if wantY := max((m.h-bh)/2, min(m.h-bh, 1), 0); y != wantY {
			t.Fatalf("overlay kind %d y = %d, want centered %d", k, y, wantY)
		}
		if want == 0 {
			want = bw
		} else if bw != want {
			t.Fatalf("overlay kind %d width = %d, want unified width %d", k, bw, want)
		}
	}

	// Narrow terminal must never overflow.
	m.w, m.h = 20, 10
	m.overlay = newOverlay(overlayHelp, "Keys & actions")
	box, x, _, _ := m.overlayBox()
	if lipgloss.Width(box) > m.w || x < 0 {
		t.Fatalf("narrow overlayHelp overflow: w=%d x=%d screen=%d", lipgloss.Width(box), x, m.w)
	}
}

func TestHelpGridWrapsVerticallyAndScrolls(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, 140, 32)
	// Wide fixed modal (inner=100) puts 3 columns on Band 1 and wraps View/Other below.
	lines100, _ := m.helpGridLines(100)
	if len(lines100) == 0 {
		t.Fatal("expected non-empty help grid")
	}
	first := ansi.Strip(lines100[0])
	if !strings.Contains(first, "Navigate") || !strings.Contains(first, "Compare") || !strings.Contains(first, "Review") {
		t.Fatalf("band 1 at inner=100 = %q, want Navigate/Compare/Review", first)
	}
	if strings.Contains(first, "View") || strings.Contains(first, "Other") {
		t.Fatalf("band 1 at inner=100 = %q, View/Other should wrap below", first)
	}

	// Medium modal (80-col terminal -> inner=72) wraps to 2 columns.
	lines72, _ := m.helpGridLines(72)
	first72 := ansi.Strip(lines72[0])
	if !strings.Contains(first72, "Navigate") || !strings.Contains(first72, "Compare") || strings.Contains(first72, "Review") {
		t.Fatalf("band 1 at inner=72 = %q, want 2 columns (Navigate/Compare)", first72)
	}

	// Narrow modal (inner=30) wraps to 1 column.
	lines30, _ := m.helpGridLines(30)
	first30 := ansi.Strip(lines30[0])
	if !strings.Contains(first30, "Navigate") || strings.Contains(first30, "Compare") {
		t.Fatalf("band 1 at inner=30 = %q, want 1 column (Navigate only)", first30)
	}
	// Even when "/ search files and code" is truncated at inner=20, the visible "/" key remains clickable.
	_, cells20 := m.helpGridLines(20)
	foundSearch := false
	for _, c := range cells20 {
		if c.action != nil && c.action.name == "search" {
			foundSearch = true
		}
	}
	if !foundSearch {
		t.Fatal("expected visible '/' key to remain clickable when description is truncated")
	}

	// Short pane PageDown caps by visible height and End+Up steps up immediately.
	m.w, m.h = 80, 14
	m.openHelp()
	m.overlayBox()
	maxH, _ := m.helpMaxHeight()
	m.scrollHelpGrid(tea.KeyPressMsg{Code: tea.KeyPgDown})
	if m.overlay.helpTop != maxH {
		t.Fatalf("PageDown helpTop = %d, want %d (must not skip rows)", m.overlay.helpTop, maxH)
	}
	m.scrollHelpGrid(tea.KeyPressMsg{Code: tea.KeyEnd})
	atEnd := m.overlay.helpTop
	m.scrollHelpGrid(tea.KeyPressMsg{Code: tea.KeyUp})
	if m.overlay.helpTop != atEnd-1 {
		t.Fatalf("End then Up helpTop = %d, want %d", m.overlay.helpTop, atEnd-1)
	}
}

func TestClippedQuitHintDoesNotDiscardComments(t *testing.T) {
	t.Parallel()
	// Both extreme narrow (9 cols) and exact truncation boundary (26 cols: "Q quit (1 pending…")
	// must NOT register the truncated quit span.
	for _, w := range []int{9, 26} {
		m := newTestModel(t, w, 10)
		m.comments.Add(review.Comment{Path: "a.go", Side: review.SideNew, Start: 1, End: 1, Text: "keep me"})
		m.overlay = newOverlay(overlayQuit, "1 unsent comment will be lost")
		_, x, y, _ := m.overlayBox()
		if len(m.overlay.hintSpans) != 0 {
			t.Fatalf("w=%d clipped quit overlay still registered %d hintSpans", w, len(m.overlay.hintSpans))
		}
		cmd := m.clickOverlay(tea.Mouse{X: x + 2, Y: y + m.overlay.hintY, Button: tea.MouseLeft})
		if cmd != nil {
			t.Fatalf("w=%d clicking clipped quit hint returned non-nil cmd", w)
		}
		if m.comments.Len() != 1 {
			t.Fatalf("w=%d comments count = %d, want 1", w, m.comments.Len())
		}
	}
}

func TestFooterPairedArmedAndNarrowBadgeClicks(t *testing.T) {
	t.Parallel()
	// Two files, multi-hunk diff for testing armed "] next file" and rebound "/" vs "[".
	m := newTestModel(t, 140, 30)
	m.changes.files = []changedFile{
		{
			Path:    "a.go",
			OldText: "package a\n1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n",
			NewText: "package a\n1x\n2\n3\n4\n5\n6\n7\n8\n9\n10x\n",
		},
		{
			Path:    "b.go",
			OldText: "package b\nold\n",
			NewText: "package b\nnew\n",
			added:   1,
			deleted: 1,
		},
	}
	m.buildBothNavigators()
	m.renderChanges()

	// PR tab "1/2/3": clicking "3" keeps tabPR, clicking "2" switches to tabAllFiles.
	m.tab = tabPR
	line, spans := m.footerLine(nil)
	plain := ansi.Strip(line)
	idx3 := strings.Index(plain, "1/2/3")
	if idx3 < 0 {
		t.Fatalf("PR footer = %q, missing 1/2/3", plain)
	}
	fn3, ok := hitSpan(spans, idx3+4)
	if !ok || fn3 == nil {
		t.Fatalf("no click span on '3' in %q", plain)
	}
	fn3(m)
	if m.tab != tabPR {
		t.Fatalf("clicking '3' switched tab to %v, want tabPR", m.tab)
	}
	fn2, ok := hitSpan(spans, idx3+2)
	if !ok || fn2 == nil {
		t.Fatalf("no click span on '2' in %q", plain)
	}
	fn2(m)
	if m.tab != tabAllFiles {
		t.Fatalf("clicking '2' switched tab to %v, want tabAllFiles", m.tab)
	}

	// Rebound "/" on next-hunk: "/" advances hunk, "/" separator is inert, "[" steps back.
	m.tab = tabChanges
	m.keys.NextHunk.SetKeys("/")
	m.keys.NextHunk.SetHelp("//[", "next/prev change")
	line, spans = m.footerLine(nil)
	plain = ansi.Strip(line)
	idxSlash := strings.Index(plain, "//[")
	if idxSlash < 0 {
		t.Fatalf("footer = %q, missing //[", plain)
	}
	fnNext, ok := hitSpan(spans, idxSlash)
	if !ok || fnNext == nil {
		t.Fatalf("no span on rebound '/' in %q", plain)
	}
	if _, sepOk := hitSpan(spans, idxSlash+1); sepOk {
		t.Fatalf("separator '/' at %d should be inert", idxSlash+1)
	}
	fnPrev, ok := hitSpan(spans, idxSlash+2)
	if !ok || fnPrev == nil {
		t.Fatalf("no span on '[' in %q", plain)
	}
	fnNext(m)
	firstHunk := m.changes.pane.cur
	fnNext(m)
	secondHunk := m.changes.pane.cur
	if secondHunk <= firstHunk {
		t.Fatalf("rebound '/' did not advance hunk: first=%d second=%d", firstHunk, secondHunk)
	}
	fnPrev(m)
	if m.changes.pane.cur != firstHunk {
		t.Fatalf("'[' did not return to first hunk: got %d want %d", m.changes.pane.cur, firstHunk)
	}

	// Armed "] next file" click advances to b.go without opening comment mode.
	m.keys.NextHunk.SetKeys("]")
	m.keys.NextHunk.SetHelp("]/[", "next/prev change")
	for range 5 {
		if m.crossStep == 1 {
			break
		}
		m.onNextHunk()
	}
	if m.crossStep != 1 {
		t.Fatalf("failed to arm crossStep, got %d", m.crossStep)
	}
	armedLine, _ := m.footerLine(nil)
	idxArmed := strings.Index(ansi.Strip(armedLine), "] next file")
	if idxArmed < 0 {
		t.Fatalf("armed footer = %q, missing '] next file'", ansi.Strip(armedLine))
	}
	footerY := bodyY + m.shownBodyHeight() + m.noticeHeight()
	m.handleMsg(tea.MouseClickMsg{X: idxArmed + 2, Y: footerY, Button: tea.MouseLeft})
	if m.mode != modeNormal || m.curChangedFile() == nil || m.curChangedFile().Path != "b.go" {
		t.Fatalf("clicking '] next file' -> mode=%v file=%v, want normal / b.go", m.mode, m.curChangedFile())
	}

	// Non-step footer click clears armed crossStep.
	m.crossStep = 1
	m.onClick(tea.Mouse{X: 2, Y: footerY, Button: tea.MouseLeft})
	if m.crossStep != 0 {
		t.Fatalf("crossStep = %d after clicking '? all keys', want 0", m.crossStep)
	}

	// Narrow pane (45 cols) keeps truncated release update badge clickable.
	mNarrow := newTestModel(t, 45, 20)
	mNarrow.release = &update.Release{Tag: "v9.9.9"}
	_, badgeSpans := mNarrow.footerLine(nil)
	if fn, ok := hitSpan(badgeSpans, 5); !ok || fn == nil {
		t.Fatal("narrow 45-col pane lost clickable release update badge")
	}
}

func TestHelpFilterSingleActionLabelsAndGridClick(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, 140, 32)
	m.openHelp()
	// Immediately press Enter before any View()/overlayBox() call.
	m.updateHelpOverlay(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.overlay == nil || m.overlay.kind != overlayHelp {
		t.Fatal("Enter on empty help query before View closed help overlay")
	}

	// Filtered queries must surface single-action labels matching their command
	// (and never return the opposite paired action).
	for _, tc := range []struct {
		query    string
		wantID   string
		forbidID string
	}{
		{"move down", "down", "up"},
		{"bottom", "bottom", "top"},
		{"page down", "page-down", "page-up"},
		{"scroll left", "collapse", "expand"},
	} {
		m.overlay.input.SetValue(tc.query)
		m.overlay.filter()
		foundWant := false
		for _, idx := range m.overlay.shown {
			it := m.overlay.items[idx]
			if it.id == tc.wantID {
				foundWant = true
			}
			if it.id == tc.forbidID {
				t.Fatalf("filter %q surfaced opposite action %q (%s)", tc.query, it.label, it.id)
			}
		}
		if !foundWant {
			t.Fatalf("filter %q did not match %q", tc.query, tc.wantID)
		}
	}

	// Filter to "quit" and click the item: must stay inert.
	m.overlay.input.SetValue("quit")
	m.overlay.filter()
	m.overlay.resetCursor()
	_, x, y, itemsY := m.overlayBox()
	cmd := m.clickOverlay(tea.Mouse{X: x + 4, Y: y + itemsY + m.overlay.cur, Button: tea.MouseLeft})
	if cmd != nil {
		t.Fatal("single-clicking 'quit' in filtered help list returned non-nil cmd")
	}

	// Clear filter and click the "3" (tab-pr) cell directly through clickOverlay.
	m.clearHelpFilter()
	_, x, y, _ = m.overlayBox()
	var prCell *helpCell
	for i := range m.overlay.helpCells {
		if m.overlay.helpCells[i].action != nil && m.overlay.helpCells[i].action.name == "tab-pr" {
			prCell = &m.overlay.helpCells[i]
			break
		}
	}
	if prCell == nil {
		t.Fatal("missing tab-pr cell in overlay.helpCells")
	}
	m.clickOverlay(tea.Mouse{X: x + 2 + prCell.x0, Y: y + m.overlay.helpGridY + prCell.y, Button: tea.MouseLeft})
	if m.tab != tabPR {
		t.Fatalf("clicking '3' in help grid -> tab=%v, want tabPR", m.tab)
	}
}

func TestCommitShiftClickRange(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, 120, 30)
	ov := newOverlay(overlayCommits, "Commits")
	ov.setItems([]overlayItem{
		{label: "c0", id: "0"},
		{label: "c1", id: "1"},
		{label: "c2", id: "2"},
		{label: "c3", id: "3"},
	})
	m.openOverlay(ov)
	_, x, y, itemsY := m.overlayBox()
	m.clickOverlay(tea.Mouse{X: x + 4, Y: y + itemsY + 2, Button: tea.MouseLeft, Mod: tea.ModShift})
	if ov.rangeStart != 0 || ov.cur != 2 {
		t.Fatalf("after Shift+click row 2: rangeStart=%d cur=%d, want 0, 2", ov.rangeStart, ov.cur)
	}
	m.clickOverlay(tea.Mouse{X: x + 4, Y: y + itemsY + 3, Button: tea.MouseLeft, Mod: tea.ModShift})
	if ov.rangeStart != 0 || ov.cur != 3 {
		t.Fatalf("after Shift+click row 3: rangeStart=%d cur=%d, want 0, 3", ov.rangeStart, ov.cur)
	}
}

func TestCommentsEditClickDeferredAndOutOfScope(t *testing.T) {
	t.Parallel()
	// 1. Out-of-scope commit comment flashes guidance via jumpToComment.
	m := newTestModel(t, 120, 30)
	m.comments.Add(review.Comment{
		Path: "a.go", Side: review.SideNew, Start: 1, End: 1,
		Text: "commit note", Anchor: review.Anchor{InDiff: true, Rev: "deadbeef1234"},
	})
	m.openComments()
	m.editSelectedComment()
	if m.overlay != nil {
		t.Fatal("editSelectedComment on out-of-scope commit comment left overlay open")
	}
	if !strings.Contains(m.flashText, "deadbee") {
		t.Fatalf("flashText = %q, want guidance naming commit", m.flashText)
	}

	// 2. Unchanged file while !allFiles.listed queues editCommentMsg and opens draft once filesMsg arrives.
	dir := t.TempDir()
	testgit.InitRepo(t, dir)
	testgit.WriteFile(t, dir, "unchanged.go", "package u\n")
	repo, err := vcs.Open(t.Context(), testgit.ToolEnv(t), dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = repo.Close() })
	m2 := newTestModel(t, 120, 30)
	m2.repo = repo
	m2.comments.Add(review.Comment{Path: "unchanged.go", Side: review.SideNew, Start: 1, End: 1, Text: "note"})
	m2.allFiles.listed = false
	m2.openComments()
	m2.editSelectedComment()
	if m2.tab != tabAllFiles || len(m2.held) != 1 {
		t.Fatalf("tab=%v held=%d, want tabAllFiles / 1", m2.tab, len(m2.held))
	}
	// Deliver filesMsg so the held editCommentMsg runs and opens the composer.
	updated, _ := m2.Update(filesMsg{gen: m2.allFiles.listing.gen, entries: []vcs.Entry{{Path: "unchanged.go"}}})
	got := updated.(*model)
	if got.mode != modeComment || got.draft == nil || got.draft.Text != "note" {
		t.Fatalf("after filesMsg: mode=%v draft=%+v, want modeComment editing 'note'", got.mode, got.draft)
	}
}

func TestOverlayScrollbarSidewaysDragAndLeadingHeader(t *testing.T) {
	t.Parallel()
	repos := make([]string, 40)
	for i := range repos {
		repos[i] = fmt.Sprintf("repo-%02d", i)
	}
	s := &startScreen{m: *newTestModel(t, 100, 22)}
	s.m.overlay = newRepoList("Repos", repos)
	s.m.overlayBox()
	ov := s.m.overlay
	if ov.scrollCol < 0 || ov.scrollThumbH < 2 {
		t.Fatalf("expected multi-cell thumb, got scrollCol=%d thumbH=%d", ov.scrollCol, ov.scrollThumbH)
	}
	// Scroll to itemsLo=1, cur=12, then press thumb and drag 1 column sideways (dy=0): must NOT shift.
	ov.cur = 12
	_, x, y, itemsY := s.m.overlayBox()
	origLo, origCur := ov.itemsLo, ov.cur
	thumbClickY := y + itemsY + ov.itemsLo + ov.scrollThumbY
	s.Update(tea.MouseClickMsg{X: x + 2 + ov.scrollCol, Y: thumbClickY, Button: tea.MouseLeft})
	s.Update(tea.MouseMotionMsg{X: x + 1 + ov.scrollCol, Y: thumbClickY, Button: tea.MouseLeft})
	if ov.itemsLo != origLo || ov.cur != origCur {
		t.Fatalf("sideways thumb drag shifted viewport: lo=%d cur=%d, want %d %d", ov.itemsLo, ov.cur, origLo, origCur)
	}
	// Vertical drag to bottom scrolls list, and release clears drag state.
	bottomY := y + itemsY + ov.itemsLo + ov.scrollH - 1
	s.Update(tea.MouseMotionMsg{X: x + 2 + ov.scrollCol, Y: bottomY, Button: tea.MouseLeft})
	if ov.itemsLo <= origLo {
		t.Fatal("dragging scrollbar down in startScreen did not scroll list")
	}
	s.Update(tea.MouseReleaseMsg{X: x + 2 + ov.scrollCol, Y: bottomY, Button: tea.MouseLeft})
	if s.m.drag.overlayScroll {
		t.Fatal("MouseReleaseMsg in startScreen did not clear drag.overlayScroll")
	}

	// Leading file header in code search on 1-row viewport must never leave cur non-cursorable.
	m := newTestModel(t, 100, 9)
	sov := newOverlay(overlaySearch, "Search")
	sov.setItems([]overlayItem{
		{label: "a.go", isHeader: true},
		{label: "func f()", id: "a.go", line: 1},
		{label: "… more"},
	})
	m.openOverlay(sov)
	sov.scrollH, sov.scrollThumbH = 1, 1
	m.drag = dragState{overlayScroll: true}
	m.dragOverlayScroll(0)
	if sov.cur >= len(sov.shown) || !sov.canHaveCursor(sov.cur) {
		t.Fatalf("dragOverlayScroll(0) landed on non-cursorable cur=%d", sov.cur)
	}
	m.dragOverlayScroll(999)
	if sov.cur >= len(sov.shown) || !sov.canHaveCursor(sov.cur) || !sov.moved {
		t.Fatalf("dragOverlayScroll(999) landed on invalid cur=%d moved=%v", sov.cur, sov.moved)
	}
}

func TestFindBarEscAndWrappedMatchClick(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, 60, 10)
	m.navigatorFocused = true
	m.openFind()
	line, spans := m.findBand(nil)
	idx := strings.Index(ansi.Strip(line), "esc")
	if idx < 0 {
		t.Fatalf("findBand = %q, missing esc", ansi.Strip(line))
	}
	fn, ok := hitSpan(spans, idx)
	if !ok || fn == nil {
		t.Fatal("missing click span on find esc")
	}
	fn(m)
	if m.mode != modeNormal || !m.navigatorFocused {
		t.Fatalf("after clicking find esc: mode=%v navigatorFocused=%v, want normal/true", m.mode, m.navigatorFocused)
	}

	// Clicking ↓ on a wrapped long line preserves p.following == false.
	m.wrap = true
	m.navigatorHidden = true
	longLine := strings.Repeat("word ", 200) + "NEEDLE"
	m.changes.files = []changedFile{{
		Path:    "a.go",
		OldText: "a\n",
		NewText: longLine + "\n",
	}}
	m.buildBothNavigators()
	m.renderChanges()
	m.openFind()
	m.find.input.SetValue("NEEDLE")
	hits := m.shownHits()
	band, _ := m.findBand(hits)
	plainBand := ansi.Strip(band)
	before, _, ok := strings.Cut(plainBand, "↓")
	if !ok {
		t.Fatalf("findBand = %q, missing ↓", plainBand)
	}
	downCol := ansi.StringWidth(before)
	footerY := bodyY + m.shownBodyHeight() + m.noticeHeight()
	m.handleMsg(tea.MouseClickMsg{X: downCol + 1, Y: footerY, Button: tea.MouseLeft})
	if m.changes.pane.following {
		t.Fatal("clicking find ↓ on wrapped match had following clobbered back to true")
	}
}

func TestCommentNewlineClickScrollsTextarea(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, 120, 30)
	m.onNextHunk()
	m.onComment()
	if m.mode != modeComment {
		t.Fatalf("mode = %v, want modeComment", m.mode)
	}
	line, spans := m.footerLine(nil)
	idx := strings.Index(ansi.Strip(line), "new line")
	if idx < 0 {
		t.Fatalf("comment footer = %q, missing 'new line'", ansi.Strip(line))
	}
	fn, ok := hitSpan(spans, idx)
	if !ok || fn == nil {
		t.Fatal("missing click span on 'new line'")
	}
	for range 4 {
		fn(m)
	}
	if c := m.commentInput.Cursor(); c == nil || c.Y >= 3 {
		t.Fatalf("after 4 newline clicks cursor = %+v, want Y < 3", c)
	}
}

func TestRow1SearchChipAndEmptyChangesFilesRestore(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, 140, 30)
	m.keys.Search.SetKeys("s")
	line, _ := m.mainTitleLine()
	plain := ansi.Strip(line)
	if !strings.Contains(plain, "s search") || strings.Contains(plain, "/ search") {
		t.Fatalf("mainTitleLine = %q, want rebound 's search'", plain)
	}

	// Empty Changes tab with hidden file list must still render clickable "files ▸".
	m.changes.files = nil
	m.buildBothNavigators()
	m.navigatorHidden = true
	emptyTitle, spans := m.mainTitleLine()
	if !strings.Contains(ansi.Strip(emptyTitle), "files ▸") || len(spans) == 0 {
		t.Fatalf("empty Changes mainTitleLine = %q (spans=%d), want clickable 'files ▸'", ansi.Strip(emptyTitle), len(spans))
	}
	spans[0].val(m)
	if m.navigatorHidden {
		t.Fatal("clicking 'files ▸' on empty Changes tab did not unhide navigator")
	}
}
