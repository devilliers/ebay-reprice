package tui

import (
	"context"
	"sync"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/devilliers/ebay-reprice/internal/model"
)

type fakeDS struct {
	mu        sync.Mutex
	listings  []model.Listing
	loadErr   error
	repriceFn func(itemID string, price float64) error
	repriced  []string
}

func (f *fakeDS) Load(context.Context) ([]model.Listing, error) {
	return f.listings, f.loadErr
}

func (f *fakeDS) Reprice(_ context.Context, itemID string, price float64, _ string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.repriced = append(f.repriced, itemID)
	if f.repriceFn != nil {
		return f.repriceFn(itemID, price)
	}
	return nil
}

func runes(s string) tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)} }

func asModel(t *testing.T, m tea.Model) Model {
	t.Helper()
	mm, ok := m.(Model)
	if !ok {
		t.Fatalf("expected tui.Model, got %T", m)
	}
	return mm
}

func TestTruncate(t *testing.T) {
	cases := map[string]struct {
		in, want string
		n        int
	}{
		"short": {"abc", "abc", 10},
		"exact": {"abcde", "abcde", 5},
		"cut":   {"abcdef", "abcd…", 5},
	}
	for name, c := range cases {
		if got := truncate(c.in, c.n); got != c.want {
			t.Errorf("%s: truncate(%q,%d)=%q want %q", name, c.in, c.n, got, c.want)
		}
	}
}

func sampleListings() []model.Listing {
	return []model.Listing{
		{ItemID: "a", Title: "Alpha", Price: 10, Currency: "GBP", Watchers: 1, Views: 5, Quantity: 1},
		{ItemID: "b", Title: "Bravo", Price: 20, Currency: "GBP", Watchers: 9, Views: 3, Quantity: 2},
		{ItemID: "c", Title: "Charlie", Price: 30, Currency: "GBP", Watchers: 4, Views: 8, Quantity: 1},
	}
}

func TestListingsMsgSortsByWatchers(t *testing.T) {
	m := New(&fakeDS{})
	out, _ := m.Update(listingsMsg(sampleListings()))
	mm := asModel(t, out)

	if mm.mode != modeTable {
		t.Errorf("mode = %v, want table", mm.mode)
	}
	// Sorted by watchers desc: b(9), c(4), a(1)
	if mm.listings[0].ItemID != "b" || mm.listings[1].ItemID != "c" || mm.listings[2].ItemID != "a" {
		t.Errorf("sort order wrong: %s %s %s",
			mm.listings[0].ItemID, mm.listings[1].ItemID, mm.listings[2].ItemID)
	}
	if mm.byID["b"] != 0 {
		t.Errorf("byID index for b = %d, want 0", mm.byID["b"])
	}
}

func TestEditAndSaveFlow(t *testing.T) {
	ds := &fakeDS{}
	m := New(ds)
	m, _ = mustModel(m.Update(listingsMsg(sampleListings())))

	// Selected row is top of table (item "b", highest watchers).
	sel, ok := m.selected()
	if !ok || sel.ItemID != "b" {
		t.Fatalf("selected = %+v ok=%v", sel, ok)
	}

	// Press "e" to edit.
	m, _ = mustModel(m.Update(runes("e")))
	if m.mode != modeEditing {
		t.Fatalf("mode = %v, want editing", m.mode)
	}

	// Type a new price and press Enter.
	m.input.SetValue("25.50")
	out, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = asModel(t, out)
	if m.mode != modeSaving {
		t.Fatalf("mode = %v, want saving", m.mode)
	}
	if cmd == nil {
		t.Fatal("expected a reprice command")
	}

	// Execute the command — it should call Reprice and emit repricedMsg.
	msg := cmd()
	rp, ok := msg.(repricedMsg)
	if !ok {
		t.Fatalf("expected repricedMsg, got %T", msg)
	}
	if rp.itemID != "b" || rp.price != 25.50 {
		t.Errorf("repricedMsg = %+v", rp)
	}
	if len(ds.repriced) != 1 || ds.repriced[0] != "b" {
		t.Errorf("Reprice not called correctly: %v", ds.repriced)
	}

	// Feed the message back; price should update in the model.
	m, _ = mustModel(m.Update(rp))
	if m.mode != modeTable {
		t.Errorf("mode after reprice = %v, want table", m.mode)
	}
	if m.listings[m.byID["b"]].Price != 25.50 {
		t.Errorf("price not updated: %v", m.listings[m.byID["b"]].Price)
	}
}

func TestEditRejectsInvalidPrice(t *testing.T) {
	m := New(&fakeDS{})
	m, _ = mustModel(m.Update(listingsMsg(sampleListings())))
	m, _ = mustModel(m.Update(runes("e")))
	m.input.SetValue("not-a-number")

	out, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = mustModelOne(out)
	if m.mode != modeEditing {
		t.Errorf("mode = %v, want still editing on invalid price", m.mode)
	}
	if m.err == nil {
		t.Error("expected an error for invalid price")
	}
	if cmd != nil {
		// A non-nil cmd here would mean we tried to save garbage.
		if _, ok := cmd().(repricedMsg); ok {
			t.Error("should not reprice with invalid input")
		}
	}
}

func TestEscCancelsEdit(t *testing.T) {
	m := New(&fakeDS{})
	m, _ = mustModel(m.Update(listingsMsg(sampleListings())))
	m, _ = mustModel(m.Update(runes("e")))
	out, _ := m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = mustModelOne(out)
	if m.mode != modeTable {
		t.Errorf("mode = %v, want table after esc", m.mode)
	}
}

func TestLoadErrorShown(t *testing.T) {
	m := New(&fakeDS{})
	out, _ := m.Update(errMsg{err: context.DeadlineExceeded})
	m = asModel(t, out)
	if m.err == nil {
		t.Error("expected error to be recorded")
	}
}

// helpers that thread the value-receiver model through Update results.

func mustModel(out tea.Model, cmd tea.Cmd) (Model, tea.Cmd) {
	mm, _ := out.(Model)
	return mm, cmd
}

func mustModelOne(out tea.Model) Model {
	mm, _ := out.(Model)
	return mm
}
