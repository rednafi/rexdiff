package tui

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/rednafi/rexdiff/internal/review"
	"github.com/rednafi/rexdiff/internal/rex"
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

// runsOwns reports whether cmd asks git who owns a directory. It stops at the
// first such command, so that it does not run a send.
func runsOwns(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	switch msg := cmd().(type) {
	case ownsMsg:
		return true
	case tea.BatchMsg:
		return slices.ContainsFunc(msg, runsOwns)
	}
	return false
}

// TestSendKeepsTurnCommand checks that no result of a send drops the command of
// the turn. The model would wait for its answer for ever.
func TestSendKeepsTurnCommand(t *testing.T) {
	t.Parallel()
	agent := func(block string) rex.Agent {
		return rex.Agent{Block: block, Cwd: "elsewhere", Status: rex.Status{App: "pi", State: rex.StateIdle}}
	}
	for _, tt := range []struct {
		name string
		mode mode
		msg  agentsMsg
	}{
		{"the list fails", modeNormal, agentsMsg{err: errors.New("no rex")}},
		{"no agent", modeNormal, agentsMsg{}},
		{"one agent", modeNormal, agentsMsg{agents: []rex.Agent{agent("a")}}},
		{"several agents", modeNormal, agentsMsg{agents: []rex.Agent{agent("a"), agent("b")}}},
		{"several agents behind the comment box", modeComment, agentsMsg{agents: []rex.Agent{agent("a"), agent("b")}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			m := newTestModel(t, 120, 30)
			m.mode, m.sends, m.agentsSampled = tt.mode, 1, true
			m.agents["old"] = &agentState{app: "pi", state: rex.StateIdle, cwd: "elsewhere", hasCwd: true}
			tt.msg.send = true
			cmd := m.onAgents(tt.msg)
			if !m.ownsAsking["elsewhere"] {
				t.Fatal("the model does not wait for the owner of the directory")
			}
			if !runsOwns(cmd) {
				t.Error("the model waits for the owner of the directory, but nothing asks for it")
			}
		})
	}
}

func TestFetchAgentsAsksOwnsOnce(t *testing.T) {
	t.Parallel()
	simScene(t, func(t *testing.T, s *sim) {
		t.Helper()
		fetch := func(msg agentsMsg) agentsMsg {
			t.Helper()
			got, ok := s.m.fetchAgents(msg)().(agentsMsg)
			if !ok || got.err != nil || len(got.agents) == 0 {
				t.Fatalf("fetchAgents = %+v, want a list of agents", got)
			}
			return got
		}
		s.m.ownsDir = nil
		if got := fetch(agentsMsg{}); !got.owns[s.agentDir] {
			t.Errorf("owns = %v, want %s in it", got.owns, s.agentDir)
		}
		if got := fetch(agentsMsg{send: true}); len(got.owns) != 0 {
			t.Errorf("a send asked git for %v", got.owns)
		}
		s.m.ownsDir = map[string]bool{s.agentDir: true}
		if got := fetch(agentsMsg{}); len(got.owns) != 0 {
			t.Errorf("a list asked git again for %v", got.owns)
		}
	})
}

// TestRepeatedNextHunkClicks clicks the place of "]" through several files. The
// bottom line changes with each click, and must not put another hint there.
func TestRepeatedNextHunkClicks(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, 160, 30)
	m.changes.files = nil
	for _, name := range []string{"a.go", "b.go", "c.go"} {
		m.changes.files = append(m.changes.files, changedFile{
			Path: name, OldText: "1\n2\n3\n4\n5\n", NewText: "1x\n2\n3\n4\n5x\n",
			added: 2, deleted: 2,
		})
	}
	m.buildBothNavigators()
	m.renderChanges()
	m.comments.Add(review.Comment{Path: "a.go", Side: review.SideNew, Start: 1, End: 1, Text: "note"})

	column := func(hint string) int {
		t.Helper()
		line, _ := m.footerLine(nil)
		before, _, ok := strings.Cut(ansi.Strip(line), hint)
		if !ok {
			t.Fatalf("footer = %q, missing %q", ansi.Strip(line), hint)
		}
		return ansi.StringWidth(before)
	}
	next, comment, send := column("]"), column("c comment"), column("s send to agent")
	footerY := bodyY + m.shownBodyHeight() + m.noticeHeight()
	armed := 0
	for i := range 8 { // two changes in each file, and an armed press between files
		m.handleMsg(tea.MouseClickMsg{X: next + 1, Y: footerY, Button: tea.MouseLeft})
		if m.mode != modeNormal || m.sends != 0 || m.flashText != "" {
			t.Fatalf("click %d hit another hint: mode=%v sends=%d flash=%q", i+1, m.mode, m.sends, m.flashText)
		}
		if m.crossStep != 0 {
			armed++
		}
		if n, c, s := column("]"), column("c comment"), column("s send to agent"); n != next || c != comment || s != send {
			t.Fatalf("click %d moved the hints: ] %d->%d, c %d->%d, s %d->%d", i+1, next, n, comment, c, send, s)
		}
	}
	if f := m.curChangedFile(); armed != 2 || f == nil || f.Path != "c.go" {
		t.Fatalf("after 8 clicks: armed %d times, file %+v, want 2 and c.go", armed, f)
	}
}

func TestOverlayScrollbarDragBackAndEdges(t *testing.T) {
	t.Parallel()
	items := make([]overlayItem, 60)
	for i := range items {
		items[i] = overlayItem{label: fmt.Sprintf("item-%02d", i), id: strconv.Itoa(i)}
	}
	for _, kind := range []overlayKind{overlayHelp, overlaySubmodules} {
		m := newTestModel(t, 80, 22)
		if kind == overlayHelp {
			m.openHelp()
		} else {
			m.openOverlay(newOverlay(kind, "Submodules"))
			m.overlay.setItems(items)
		}
		ov := m.overlay
		_, x, y, itemsY := m.overlayBox()
		top, topRow := func() int { return ov.itemsLo }, y+itemsY
		if kind == overlayHelp {
			top, topRow = func() int { return ov.helpTop }, y+ov.helpGridY
		}
		barX := x + 2 + ov.scrollCol

		// The thumb follows the mouse down, and back to where it was.
		m.onClick(tea.Mouse{X: barX, Y: topRow, Button: tea.MouseLeft})
		m.onDrag(tea.Mouse{X: barX, Y: topRow + 4, Button: tea.MouseLeft})
		if top() == 0 {
			t.Fatalf("kind %d: a drag down does not scroll", kind)
		}
		m.onDrag(tea.Mouse{X: barX, Y: topRow, Button: tea.MouseLeft})
		if top() != 0 {
			t.Errorf("kind %d: a drag back to the start leaves the top at %d, want 0", kind, top())
		}
		m.onMouseUp(tea.Mouse{X: barX, Y: topRow, Button: tea.MouseLeft})

		// The padding and the border beside the scrollbar are not part of it.
		for _, dx := range []int{1, 2} {
			ov.cur = 0 // a second click on the row of the cursor would choose it
			m.clickOverlay(tea.Mouse{X: barX + dx, Y: topRow + ov.scrollH - 1, Button: tea.MouseLeft})
			if m.drag.overlayScroll || top() != 0 {
				t.Errorf("kind %d: a click %d columns right of the scrollbar scrolls to %d", kind, dx, top())
			}
		}
	}
}

func TestHelpWheelStopsAtEnd(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, 80, 22)
	m.openHelp()
	m.overlayBox()
	maxTop := m.layoutHelpGrid(max(m.overlayWidth()-4, 1)).maxTop
	for range 40 {
		m.onWheel(tea.Mouse{X: 40, Y: 10, Button: tea.MouseWheelDown})
	}
	if m.overlay.helpTop != maxTop {
		t.Fatalf("helpTop = %d after the wheel, want %d", m.overlay.helpTop, maxTop)
	}
	m.onWheel(tea.Mouse{X: 40, Y: 10, Button: tea.MouseWheelUp})
	if m.overlay.helpTop != maxTop-wheelStep {
		t.Fatalf("helpTop = %d after one step up, want %d", m.overlay.helpTop, maxTop-wheelStep)
	}
}

// TestHelpEndMatchesBox presses End before the first draw. The scrollbar takes
// two columns, so at some widths the grid gets longer than without it.
func TestHelpEndMatchesBox(t *testing.T) {
	t.Parallel()
	for w := 12; w <= 140; w++ {
		m := newTestModel(t, w, 20)
		m.openHelp()
		m.scrollHelpGrid(tea.KeyPressMsg{Code: tea.KeyEnd})
		got := m.overlay.helpTop
		m.overlayBox()
		maxH, _ := m.helpMaxHeight()
		if want := max(m.overlay.helpTotal-maxH, 0); got != want {
			t.Errorf("at %d columns, End goes to line %d, want %d", w, got, want)
		}
	}
}

// TestNarrowOverlayRowsMatchClicks checks that the input takes one line, so that
// each row is where a click looks for it.
func TestNarrowOverlayRowsMatchClicks(t *testing.T) {
	t.Parallel()
	row := func(box string, y int) string { return ansi.Strip(strings.Split(box, "\n")[y]) }
	for w := 17; w <= 24; w++ {
		m := newTestModel(t, w, 24)
		m.openOverlay(newOverlay(overlaySubmodules, "Submodules"))
		m.overlay.setItems([]overlayItem{{label: "one", id: "1"}, {label: "two", id: "2"}})
		m.overlay.input.SetValue("a query that is too long")
		if box, _, _, itemsY := m.overlayBox(); !strings.Contains(row(box, itemsY+1), "two") {
			t.Errorf("at %d columns, a click on %q acts on two", w, row(box, itemsY+1))
		}

		m.openHelp()
		if box, _, _, _ := m.overlayBox(); !strings.Contains(row(box, m.overlay.helpGridY), "Navigate") {
			t.Errorf("at %d columns, the grid starts at %q", w, row(box, m.overlay.helpGridY))
		}
		m.overlay.input.SetValue("a query that is too long") // without a filter, all the rows stay
		if box, _, _, itemsY := m.overlayBox(); !strings.Contains(row(box, itemsY), "▶") || !strings.Contains(row(box, m.overlay.hintY), "enter") {
			t.Errorf("at %d columns, the first row is %q and the hint is %q", w, row(box, itemsY), row(box, m.overlay.hintY))
		}
	}
}

// TestTinyOverlayBorderIsInert clicks everywhere on screens too short for a row.
func TestTinyOverlayBorderIsInert(t *testing.T) {
	t.Parallel()
	for h := 1; h <= 4; h++ {
		m := newTestModel(t, 60, h)
		m.openOverlay(newOverlay(overlaySubmodules, "Submodules"))
		for i := range 20 {
			m.overlay.items = append(m.overlay.items, overlayItem{label: fmt.Sprintf("m%d", i), id: strconv.Itoa(i)})
		}
		m.overlay.filter()
		list := m.overlay
		m.openHelp()
		help := m.overlay
		help.input.SetValue("e")
		help.filter()
		grid := newOverlay(overlayHelp, "Keys & actions")
		grid.setItems(m.helpFilterItems())
		for name, ov := range map[string]*overlay{"list": list, "filtered help": help, "help": grid} {
			m.openOverlay(ov)
			box, x, y, _ := m.overlayBox()
			for dy := range lipgloss.Height(box) {
				for dx := range lipgloss.Width(box) {
					cmd := m.clickOverlay(tea.Mouse{X: x + dx, Y: y + dy, Button: tea.MouseLeft})
					if cmd != nil || m.overlay != ov || m.drag.overlayScroll {
						t.Fatalf("%s at %d rows: a click at %d,%d acts on a hidden row", name, h, dx, dy)
					}
				}
			}
		}
	}
}

func TestHelpEnterRunHintDoesNotQuit(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, 120, 32)
	clickRun := func(query string) tea.Cmd {
		t.Helper()
		m.openHelp()
		m.overlay.input.SetValue(query)
		m.overlay.filter()
		m.overlay.resetCursor()
		_, x, y, _ := m.overlayBox()
		return m.clickOverlay(tea.Mouse{X: x + 2, Y: y + m.overlay.hintY, Button: tea.MouseLeft})
	}
	if cmd := clickRun("quit"); cmd != nil || m.overlay == nil {
		t.Error("a click on enter run quits rexdiff")
	}
	if clickRun("all files"); m.overlay != nil || m.tab != tabAllFiles {
		t.Errorf("a click on enter run does not open the Files tab: tab=%v", m.tab)
	}
	// The key still quits.
	m.openHelp()
	m.overlay.input.SetValue("quit")
	m.overlay.filter()
	m.overlay.resetCursor()
	if cmd := m.updateHelpOverlay(tea.KeyPressMsg{Code: tea.KeyEnter}); cmd == nil {
		t.Error("Enter on quit does nothing")
	}
}

func TestStalePRBranchIsIgnored(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, 120, 30)
	f := &m.pr.fetch
	f.seen, f.branch = true, "main"
	m.pr.pr = &vcs.PR{Number: 7}
	m.reloadPR()
	older := f.branchGen
	m.reloadPR()
	if cmd := m.onPRBranch(prBranchMsg{gen: older, branch: "old"}); cmd != nil || f.branch != "main" || m.pr.pr == nil {
		t.Fatalf("a stale read of the branch counts: branch=%q pr=%v", f.branch, m.pr.pr)
	}
	if cmd := m.onPRBranch(prBranchMsg{gen: f.branchGen, branch: "feat"}); cmd == nil || f.branch != "feat" || m.pr.pr != nil {
		t.Fatalf("the latest read of the branch does not count: branch=%q pr=%v", f.branch, m.pr.pr)
	}
}

func TestDeferredEditKeepsItsComment(t *testing.T) {
	t.Parallel()
	open := func() *model {
		dir := t.TempDir()
		testgit.InitRepo(t, dir)
		testgit.WriteFile(t, dir, "a.go", "package a\n")
		repo, err := vcs.Open(t.Context(), testgit.ToolEnv(t), dir)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = repo.Close() })
		m := newTestModel(t, 120, 30)
		m.repo = repo
		// Both are from the Files tab, on a file that also has changes.
		for _, text := range []string{"first", "second"} {
			m.comments.Add(review.Comment{Path: "a.go", Side: review.SideNew, Start: 1, End: 1, Text: text})
		}
		m.openComments()
		m.overlay.cur = 0
		m.editSelectedComment()
		if m.tab != tabAllFiles || len(m.held) != 1 || m.mode == modeComment {
			t.Fatalf("tab=%v held=%d mode=%v, want the edit to wait for the Files tab", m.tab, len(m.held), m.mode)
		}
		return m
	}
	files := func(m *model) filesMsg {
		return filesMsg{gen: m.allFiles.listing.gen, entries: []vcs.Entry{{Path: "a.go"}}}
	}

	m := open()
	id := m.overlay.items[0].comment
	m.overlay.cur = 1
	m.Update(files(m))
	if m.mode != modeComment || m.draft == nil || m.draft.editID != id || m.draft.itemRow != 0 {
		t.Errorf("mode=%v draft=%+v, want an edit of comment %d from row 0", m.mode, m.draft, id)
	}

	// The send ends first and takes the comment away.
	m = open()
	id = m.overlay.items[0].comment
	m.sends = 1
	m.Update(sentMsg{sent: map[int]string{id: m.comments.Find(id).Text}})
	m.Update(files(m))
	if m.mode == modeComment || m.comments.Len() != 1 {
		t.Errorf("mode=%v draft=%+v, want no edit of the other comment", m.mode, m.draft)
	}
}

func TestHelpKeysAndFilterText(t *testing.T) {
	t.Parallel()
	press := func(m *model, keys ...tea.KeyPressMsg) {
		for _, k := range keys {
			m.onKey(k)
		}
	}
	letter := func(r rune) tea.KeyPressMsg { return tea.KeyPressMsg{Code: r, Text: string(r)} }
	ctrlG := tea.KeyPressMsg{Code: 'g', Mod: tea.ModCtrl}
	for _, tt := range []struct {
		name  string
		bound []string
		keys  []tea.KeyPressMsg
		query string // of the open help
		open  bool
		hint  string
	}{
		{"? closes", []string{"?"}, []tea.KeyPressMsg{letter('?')}, "", false, "? or esc close"},
		{"? is text after text", []string{"?"}, []tea.KeyPressMsg{letter('a'), letter('?')}, "a?", true, "? or esc close"},
		{"h is text", []string{"h"}, []tea.KeyPressMsg{letter('h'), letter('i')}, "hi", true, " · esc close"},
		{"another key closes", []string{"h", "?"}, []tea.KeyPressMsg{letter('?')}, "", false, "? or esc close"},
		{"ctrl+g closes", []string{"ctrl+g"}, []tea.KeyPressMsg{ctrlG}, "", false, "ctrl+g or esc close"},
		{"ctrl+g closes after text", []string{"ctrl+g"}, []tea.KeyPressMsg{letter('a'), ctrlG}, "", false, "ctrl+g or esc close"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			m := newTestModel(t, 120, 32)
			m.keys.Keys.SetKeys(tt.bound...)
			m.openHelp()
			if hint, _ := m.helpHint(); !strings.HasSuffix(ansi.Strip(hint), tt.hint) {
				t.Errorf("hint = %q, want %q at its end", ansi.Strip(hint), tt.hint)
			}
			press(m, tt.keys...)
			if open := m.overlay != nil; open != tt.open {
				t.Fatalf("the help is open: %v, want %v", open, tt.open)
			}
			if tt.open && m.overlay.input.Value() != tt.query {
				t.Errorf("query = %q, want %q", m.overlay.input.Value(), tt.query)
			}
		})
	}
}

func TestHelpFilterKeywords(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, 120, 32)
	m.openHelp()
	ov := m.overlay
	for _, tt := range []struct {
		query string
		want  []string // the IDs of all the rows
	}{
		{"move up", []string{"up"}},
		{"split", []string{"split"}},
		{"hunk", []string{"next-hunk", "prev-hunk"}},
		{"next hunk", []string{"next-hunk"}},
		{"Fold", []string{"collapse", "expand"}},
		{"unfold", []string{"expand"}},
		{"collapse", []string{"collapse"}},
		{"resize", []string{"navigator-grow", "navigator-shrink"}},
		{"focus", []string{"focus"}},
		{"zzz", nil},
	} {
		ov.input.SetValue(tt.query)
		ov.filter()
		ov.resetCursor()
		var got []string
		for _, i := range ov.shown {
			got = append(got, ov.items[i].id)
		}
		if !slices.Equal(got, tt.want) {
			t.Errorf("%q finds %q, want %q", tt.query, got, tt.want)
		}
	}

	// Nothing matches zzz, so the hint has no Enter, and its Esc is in its place.
	_, x, y, _ := m.overlayBox()
	if hint, _ := m.helpHint(); ansi.Strip(hint) != "esc clear" {
		t.Errorf("hint = %q, want only esc clear", ansi.Strip(hint))
	}
	m.clickOverlay(tea.Mouse{X: x + 2, Y: y + ov.hintY, Button: tea.MouseLeft})
	if m.overlay != ov || ov.input.Value() != "" {
		t.Errorf("a click on esc clear leaves the query %q", ov.input.Value())
	}
}

func TestPickerHints(t *testing.T) {
	t.Parallel()
	one := []overlayItem{{label: "one", id: "1"}}
	for _, tt := range []struct {
		name    string
		kind    overlayKind
		items   []overlayItem
		query   string
		loading bool
		want    string
	}{
		{"base", overlayBase, one, "", false, "enter compare · esc cancel"},
		{"base with a ref", overlayBase, one, "v1.0", false, "enter compare · esc cancel"},
		{"base with a blank", overlayBase, one, "  ", false, "esc cancel"},
		{"base loads", overlayBase, nil, "v1.0", true, "esc cancel"},
		{"submodules", overlaySubmodules, one, "", false, "enter switch · esc cancel"},
		{"submodules without a match", overlaySubmodules, one, "zzz", false, "esc cancel"},
		{"agents", overlayAgents, one, "", false, "enter send · esc cancel"},
		{"agents without a match", overlayAgents, one, "zzz", false, "esc cancel"},
		{"repositories", overlayRepos, one, "", false, "enter open · esc quit"},
		{"repositories without a match", overlayRepos, one, "zzz", false, "esc quit"},
		{"line", overlayGotoLine, nil, "", false, "esc cancel"},
		{"line 12", overlayGotoLine, nil, "12", false, "enter go · esc cancel"},
		{"last line", overlayGotoLine, nil, "$", false, "enter go · esc cancel"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			m := newTestModel(t, 100, 24)
			ov := newOverlay(tt.kind, "Title")
			ov.loading = tt.loading
			ov.input.SetValue(tt.query)
			ov.setItems(tt.items)
			m.openOverlay(ov)
			box, x, y, _ := m.overlayBox()
			row := strings.Split(ansi.Strip(box), "\n")[ov.hintY]
			if got := strings.Trim(row, "│ "); got != tt.want {
				t.Fatalf("hint = %q, want %q", got, tt.want)
			}
			before, _, _ := strings.Cut(tt.want, "esc")
			cmd := m.clickOverlay(tea.Mouse{X: x + 2 + ansi.StringWidth(before), Y: y + ov.hintY, Button: tea.MouseLeft})
			if quit := cmd != nil; quit != (tt.kind == overlayRepos) || quit == (m.overlay == nil) {
				t.Errorf("a click on esc: quits %v, list open %v", quit, m.overlay != nil)
			}
		})
	}

	// On a narrow screen, the note must not wrap and move the hint.
	m := newTestModel(t, 32, 24)
	ov := newOverlay(overlayBase, "Base")
	ov.input.SetValue("v1.0")
	ov.setItems(one)
	m.openOverlay(ov)
	box, _, _, _ := m.overlayBox()
	rows := strings.Split(ansi.Strip(box), "\n")
	if !strings.Contains(rows[ov.hintY], "enter compare") || !strings.Contains(rows[ov.hintY-2], "no matches · enter") {
		t.Errorf("the note or the hint has moved:\n%s", ansi.Strip(box))
	}

	// A click on Enter does the same as the key.
	s := &startScreen{m: *newTestModel(t, 100, 24)}
	s.m.openOverlay(newRepoList("Repos", []string{"a", "b"}))
	_, x, y, _ := s.m.overlayBox()
	_, cmd := s.Update(tea.MouseClickMsg{X: x + 2, Y: y + s.m.overlay.hintY, Button: tea.MouseLeft})
	if cmd == nil || cmd() != repoPickedMsg("a") {
		t.Error("a click on enter open does not open the repository")
	}
}

func TestPickerSideBorderIsInert(t *testing.T) {
	t.Parallel()
	for _, kind := range []overlayKind{overlaySubmodules, overlayHelp} {
		m := newTestModel(t, 100, 24)
		m.openHelp()
		if kind != overlayHelp {
			m.openOverlay(newOverlay(kind, "Submodules"))
			m.overlay.setItems([]overlayItem{{label: "one", id: "1"}, {label: "two", id: "2"}})
		} else {
			m.overlay.input.SetValue("all files")
			m.overlay.filter()
		}
		ov := m.overlay
		box, x, y, itemsY := m.overlayBox()
		w := lipgloss.Width(box)
		for _, dx := range []int{0, 1, w - 2, w - 1} {
			for i := range ov.shown {
				if cmd := m.clickOverlay(tea.Mouse{X: x + dx, Y: y + itemsY + i, Button: tea.MouseLeft}); cmd != nil || m.overlay != ov || ov.cur != 0 {
					t.Fatalf("kind %d: a click on column %d of %d acts on row %d", kind, dx, w, i)
				}
			}
		}
		m.clickOverlay(tea.Mouse{X: x + 2, Y: y + itemsY, Button: tea.MouseLeft})
		if m.overlay != nil {
			t.Errorf("kind %d: a click on the first column of the row does nothing", kind)
		}
	}
}

func TestCodeSearchErrorStaysInCodeMode(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, 100, 30)
	deep := strings.Repeat("deep/", 30) + "name.go"
	m.allFiles.entries = []vcs.Entry{{Path: deep}}
	m.openSearch()
	screen := func() string { box, _, _, _ := m.overlayBox(); return ansi.Strip(box) }
	toggle := func() { m.updateOverlay(tea.KeyPressMsg{Code: tea.KeyTab}) }

	if toggle(); !strings.Contains(screen(), "type to search code") || strings.Contains(screen(), "no matches") {
		t.Errorf("without a query, the code search shows:\n%s", screen())
	}
	toggle()
	m.overlay.input.SetValue("name")
	m.refreshSearch()
	m.onGrep(grepMsg{gen: m.grepGen, err: errors.New("grep broke")})
	if s := screen(); strings.Contains(s, "grep broke") || strings.Count(s, "/name.go") != 2 || !strings.Contains(s, "files 1") {
		t.Errorf("the files are not in the list and over the preview:\n%s", s)
	}
	if s := screen(); m.overlay.search.preview == nil || !strings.Contains(s, "│   no preview") {
		t.Errorf("the note of the preview is not in line with the rows:\n%s", s)
	}
	if toggle(); !strings.Contains(screen(), "grep broke") {
		t.Errorf("the code search does not show its error:\n%s", screen())
	}
	if toggle(); strings.Contains(screen(), "grep broke") || m.overlay.curItem() == nil {
		t.Errorf("back in the files, the search shows:\n%s", screen())
	}
}

// TestSearchMousePreview checks that the mouse renders the preview before the
// next draw. Only then does Update wait for the colors.
func TestSearchMousePreview(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, 100, 30)
	for i := range 40 {
		m.allFiles.entries = append(m.allFiles.entries, vcs.Entry{Path: fmt.Sprintf("f%02d.go", i)})
	}
	m.openSearch()
	_, x, y, itemsY := m.overlayBox()
	ov := m.overlay
	check := func(what string) {
		t.Helper()
		if ov.cur == 0 || ov.search.preview == nil || ov.search.preview.path != ov.curItem().id {
			t.Errorf("%s: the preview is %+v, and the cursor is on row %d", what, ov.search.preview, ov.cur)
		}
	}
	m.onWheel(tea.Mouse{X: x + 4, Y: y + itemsY, Button: tea.MouseWheelDown})
	check("wheel")
	m.clickOverlay(tea.Mouse{X: x + 4, Y: y + itemsY + 3, Button: tea.MouseLeft})
	check("click")
	m.clickOverlay(tea.Mouse{X: x + 2 + ov.scrollCol, Y: y + itemsY + ov.scrollH - 1, Button: tea.MouseLeft})
	check("scrollbar")
}

func TestShiftEnterFindsPrevious(t *testing.T) {
	t.Parallel()
	m := newTestModel(t, 100, 30)
	m.changes.files = []changedFile{{Path: "a.go", NewText: "hit 1\nhit 2\nhit 3\n"}}
	m.buildBothNavigators()
	m.renderChanges()
	m.openFind()
	m.find.input.SetValue("hit")
	enter, shiftEnter := tea.KeyPressMsg{Code: tea.KeyEnter}, tea.KeyPressMsg{Code: tea.KeyEnter, Mod: tea.ModShift}
	for i, tt := range []struct {
		key  tea.KeyPressMsg
		want string
	}{{enter, "1/3"}, {enter, "2/3"}, {shiftEnter, "1/3"}, {shiftEnter, "3/3"}, {enter, "1/3"}} {
		m.onKey(tt.key)
		if band, _ := m.findBand(m.shownHits()); !strings.Contains(ansi.Strip(band), tt.want) {
			t.Errorf("step %d, %s: find bar = %q, want %s", i+1, tt.key, ansi.Strip(band), tt.want)
		}
	}
}

// TestHintClickAfterMessage clicks the place of "c comment" on the bottom line
// while a message comes and goes. The message puts "? all keys" there.
func TestHintClickAfterMessage(t *testing.T) {
	t.Parallel()
	const message = "ten column"
	setup := func(t *testing.T) (m *model, click func(dx int)) {
		t.Helper()
		m = newTestModel(t, 160, 30)
		m.onNextHunk() // to a line that takes a comment
		column := func(hint string) int {
			line, _ := m.footerLine(nil)
			before, _, _ := strings.Cut(ansi.Strip(line), hint)
			return ansi.StringWidth(before)
		}
		x := column("c comment")
		m.flash(message)
		if got := column("? all keys"); got != x {
			t.Fatalf("the message puts ? all keys at %d, want %d", got, x)
		}
		m.setFlash("")
		y := bodyY + m.shownBodyHeight() + m.noticeHeight()
		return m, func(dx int) { m.onClick(tea.Mouse{X: x + 1 + dx, Y: y, Button: tea.MouseLeft}) }
	}
	comment := func(t *testing.T, m *model, click func(int)) {
		t.Helper()
		if click(0); m.mode != modeComment {
			t.Fatal("a click on c comment does not open the comment box")
		}
		m.cancelCommentDraft()
	}

	t.Run("a message comes", func(t *testing.T) {
		t.Parallel()
		synctest.Test(t, func(t *testing.T) {
			m, click := setup(t)
			comment(t, m, click)
			m.flash(message)
			for i := range 3 {
				time.Sleep(hintSettle - time.Millisecond)
				if click(0); m.overlay != nil {
					t.Fatalf("fast click %d opens the help, which the message moved there", i+2)
				}
			}
			time.Sleep(hintSettle)
			if click(0); m.overlay == nil {
				t.Error("after a pause, a click on ? all keys does nothing")
			}
		})
	})
	t.Run("a message goes", func(t *testing.T) {
		t.Parallel()
		synctest.Test(t, func(t *testing.T) {
			m, click := setup(t)
			m.flash(message)
			if click(0); m.overlay == nil {
				t.Fatal("a click on ? all keys does not open the help")
			}
			m.closeOverlay()
			time.Sleep(flashTimeout + time.Millisecond)
			if m.onTick(); m.flashText != "" {
				t.Fatalf("the message %q stays", m.flashText)
			}
			if click(0); m.mode != modeNormal {
				t.Error("a click opens the comment box, whose hint came when the message went")
			}
			time.Sleep(hintSettle)
			comment(t, m, click)
		})
	})
	t.Run("a click beside it", func(t *testing.T) {
		t.Parallel()
		m, click := setup(t)
		comment(t, m, click)
		m.flash(message)
		if click(1); m.overlay == nil {
			t.Error("a click in another place does nothing")
		}
	})
}
