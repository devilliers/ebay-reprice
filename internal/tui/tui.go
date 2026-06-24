// Package tui implements the interactive Bubble Tea interface: a table of
// active listings (title, price, watchers, views) where you can select a row,
// edit its price inline, and push the change back to eBay.
package tui

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"time"

	"github.com/charmbracelet/bubbles/table"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/devilliers/ebay-reprice/internal/model"
)

// DataSource is what the TUI needs from the eBay layer.
type DataSource interface {
	Load(ctx context.Context) ([]model.Listing, error)
	Reprice(ctx context.Context, itemID string, price float64, currency string) error
}

type mode int

const (
	modeLoading mode = iota
	modeTable
	modeEditing
	modeSaving
)

type (
	listingsMsg []model.Listing
	repricedMsg struct {
		itemID string
		price  float64
	}
	errMsg struct{ err error }
)

var (
	titleStyle  = lipgloss.NewStyle().Bold(true).Padding(0, 1)
	statusStyle = lipgloss.NewStyle().Faint(true).Padding(0, 1)
	errStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("9")).Padding(0, 1)
)

// Model is the root Bubble Tea model.
type Model struct {
	ds       DataSource
	table    table.Model
	input    textinput.Model
	listings []model.Listing
	byID     map[string]int // itemID -> index in listings
	mode     mode
	status   string
	err      error
}

// New builds the TUI model and kicks off the initial load.
func New(ds DataSource) Model {
	cols := []table.Column{
		{Title: "Item ID", Width: 14},
		{Title: "Title", Width: 44},
		{Title: "Price", Width: 12},
		{Title: "Watch", Width: 6},
		{Title: "Views", Width: 7},
		{Title: "Qty", Width: 5},
	}
	t := table.New(table.WithColumns(cols), table.WithFocused(true), table.WithHeight(18))
	st := table.DefaultStyles()
	st.Header = st.Header.Bold(true).BorderBottom(true)
	st.Selected = st.Selected.Bold(true).Foreground(lipgloss.Color("0")).Background(lipgloss.Color("12"))
	t.SetStyles(st)

	in := textinput.New()
	in.Prompt = "New price: "
	in.CharLimit = 12

	return Model{
		ds:     ds,
		table:  t,
		input:  in,
		byID:   map[string]int{},
		mode:   modeLoading,
		status: "Loading active listings…",
	}
}

// Init starts the first data load.
func (m Model) Init() tea.Cmd { return m.loadCmd() }

func (m Model) loadCmd() tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		ls, err := m.ds.Load(ctx)
		if err != nil {
			return errMsg{err}
		}
		return listingsMsg(ls)
	}
}

func (m Model) repriceCmd(itemID string, price float64, currency string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		if err := m.ds.Reprice(ctx, itemID, price, currency); err != nil {
			return errMsg{err}
		}
		return repricedMsg{itemID: itemID, price: price}
	}
}

func (m *Model) rebuildRows() {
	sort.Slice(m.listings, func(i, j int) bool { return m.listings[i].Watchers > m.listings[j].Watchers })
	rows := make([]table.Row, 0, len(m.listings))
	m.byID = make(map[string]int, len(m.listings))
	for i, l := range m.listings {
		m.byID[l.ItemID] = i
		rows = append(rows, table.Row{
			l.ItemID,
			truncate(l.Title, 44),
			fmt.Sprintf("%s %.2f", l.Currency, l.Price),
			strconv.Itoa(l.Watchers),
			strconv.Itoa(l.Views),
			strconv.Itoa(l.Quantity),
		})
	}
	m.table.SetRows(rows)
}

func (m Model) selected() (model.Listing, bool) {
	row := m.table.SelectedRow()
	if row == nil {
		return model.Listing{}, false
	}
	idx, ok := m.byID[row[0]]
	if !ok {
		return model.Listing{}, false
	}
	return m.listings[idx], true
}

// Update handles messages and key input.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case listingsMsg:
		m.listings = []model.Listing(msg)
		m.rebuildRows()
		m.mode = modeTable
		m.status = fmt.Sprintf("%d active listings — sorted by watchers", len(m.listings))
		m.err = nil
		return m, nil

	case repricedMsg:
		if idx, ok := m.byID[msg.itemID]; ok {
			m.listings[idx].Price = msg.price
			m.rebuildRows()
		}
		m.mode = modeTable
		m.status = fmt.Sprintf("Updated %s to %.2f ✓", msg.itemID, msg.price)
		return m, nil

	case errMsg:
		m.err = msg.err
		if m.mode == modeSaving || m.mode == modeLoading {
			m.mode = modeTable
		}
		return m, nil

	case tea.KeyMsg:
		switch m.mode {
		case modeEditing:
			return m.updateEditing(msg)
		default:
			return m.updateTable(msg)
		}
	}

	var cmd tea.Cmd
	m.table, cmd = m.table.Update(msg)
	return m, cmd
}

func (m Model) updateTable(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q", "ctrl+c":
		return m, tea.Quit
	case "r":
		m.mode = modeLoading
		m.status = "Refreshing…"
		return m, m.loadCmd()
	case "e", "enter":
		if l, ok := m.selected(); ok {
			m.mode = modeEditing
			m.input.SetValue(fmt.Sprintf("%.2f", l.Price))
			m.input.Focus()
			m.status = fmt.Sprintf("Editing %s (%s) — Enter to save, Esc to cancel", l.Title, l.ItemID)
		}
		return m, nil
	}
	var cmd tea.Cmd
	m.table, cmd = m.table.Update(msg)
	return m, cmd
}

func (m Model) updateEditing(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.mode = modeTable
		m.input.Blur()
		m.status = "Cancelled"
		return m, nil
	case "enter":
		l, ok := m.selected()
		if !ok {
			m.mode = modeTable
			return m, nil
		}
		price, err := strconv.ParseFloat(m.input.Value(), 64)
		if err != nil || price <= 0 {
			m.err = fmt.Errorf("invalid price %q", m.input.Value())
			return m, nil
		}
		m.mode = modeSaving
		m.input.Blur()
		m.err = nil
		m.status = fmt.Sprintf("Saving %s → %.2f…", l.ItemID, price)
		return m, m.repriceCmd(l.ItemID, price, l.Currency)
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	return m, cmd
}

// View renders the UI.
func (m Model) View() string {
	header := titleStyle.Render("eBay Reprice — UK")
	var body string
	switch m.mode {
	case modeLoading:
		body = statusStyle.Render(m.status)
	case modeEditing:
		body = m.table.View() + "\n\n" + titleStyle.Render(m.input.View())
	default:
		body = m.table.View()
	}

	footer := statusStyle.Render("↑/↓ move · e/enter edit price · r refresh · q quit")
	status := statusStyle.Render(m.status)
	if m.err != nil {
		status = errStyle.Render("error: " + m.err.Error())
	}
	return fmt.Sprintf("%s\n%s\n\n%s\n%s", header, status, body, footer)
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	if n <= 1 {
		return s[:n]
	}
	return s[:n-1] + "…"
}
