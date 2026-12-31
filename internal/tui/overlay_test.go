package tui

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
)

func TestOverlayScrollbar(t *testing.T) {
	t.Parallel()
	m := model{w: 100, h: 30}
	ov := newOverlay(overlaySubmodules, "submodules")
	m.overlay = ov

	// Short list: no scrollbar.
	ov.setItems([]overlayItem{{label: "a", id: "a"}, {label: "b", id: "b"}})
	rows, _ := m.overlayItems(60, 10)
	for i, r := range rows {
		if strings.ContainsAny(r, "┃│") {
			t.Errorf("short list row %d = %q, want no scrollbar", i, r)
		}
	}

	// Long list (40 items in 10 visible rows): shows thumb at top, then at bottom.
	items := make([]overlayItem, 40)
	for i := range items {
		items[i] = overlayItem{label: fmt.Sprintf("mono/libs/svc-%02d", i+1), id: strconv.Itoa(i)}
	}
	ov.setItems(items)
	rows, _ = m.overlayItems(60, 10)
	if len(rows) != 10 {
		t.Fatalf("len(rows) = %d, want 10", len(rows))
	}
	if !strings.Contains(rows[0], "┃") || !strings.Contains(rows[9], "│") {
		t.Errorf("at top: row[0]=%q row[9]=%q, want thumb at top and track at bottom", rows[0], rows[9])
	}

	ov.cur = len(items) - 1
	rows, _ = m.overlayItems(60, 10)
	if !strings.Contains(rows[0], "│") || !strings.Contains(rows[9], "┃") {
		t.Errorf("at bottom: row[0]=%q row[9]=%q, want track at top and thumb at bottom", rows[0], rows[9])
	}
}

func TestOverlaySubmodulesLoadingNote(t *testing.T) {
	t.Parallel()
	m := model{w: 100, h: 30}
	ov := newOverlay(overlaySubmodules, "submodules")
	ov.loading = true
	m.overlay = ov

	if got := m.emptyListNote(); got != "loading submodules…" {
		t.Errorf("emptyListNote while loading = %q, want %q", got, "loading submodules…")
	}
	ov.loading = false
	if got := m.emptyListNote(); got != "no matches" {
		t.Errorf("emptyListNote after load = %q, want %q", got, "no matches")
	}
}
