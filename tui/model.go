// Package tui provides an interactive terminal user interface for subnet calculations.
// It uses Bubble Tea for the TUI framework and allows users to interactively split
// and join subnets, visualize subnet hierarchies, and export results as JSON.
package tui

import (
	"encoding/base64"
	"fmt"
	"net/netip"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/help"
	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/JakeTRogers/subnetCalc/formatter"
	"github.com/JakeTRogers/subnetCalc/internal/ui"
	"github.com/JakeTRogers/subnetCalc/subnet"
)

const (
	// maxHistorySize is the maximum number of undo/redo entries to keep.
	// Oldest entries are dropped when this limit is exceeded.
	maxHistorySize = 50
)

// historyEntry captures model state for undo/redo operations.
// It stores a deep copy of the tree and view state at a point in time.
type historyEntry struct {
	root           *SubnetNode // Deep copy of the subnet tree
	cursor         int         // Cursor position
	scrollOffset   int         // Horizontal scroll offset
	verticalScroll int         // Vertical scroll offset
}

// Model is the Bubble Tea model for the interactive subnet TUI.
// It maintains the subnet tree state, cursor position, viewport dimensions,
// and UI components like help and status messages.
type Model struct {
	root            *SubnetNode    // Root of the subnet tree
	rows            []*SubnetNode  // Flattened list of visible leaf nodes
	cursor          int            // Current row selection
	width           int            // Terminal width
	height          int            // Terminal height
	maxPrefixLength int            // Longest Prefix Length of the address family (32 or 128)
	initialPrefix   int            // The starting prefix length
	scrollOffset    int            // Horizontal scroll offset for split columns
	verticalScroll  int            // Vertical scroll offset for rows
	help            help.Model     // Help component
	keys            keyMap         // Key bindings
	statusMsg       string         // Status message to display
	undoStack       []historyEntry // Stack of previous states for undo
	redoStack       []historyEntry // Stack of undone states for redo
}

// NewModel creates a new TUI model from a CIDR string.
// A non-zero prefixLength divides the Network into Subnets of that Prefix Length;
// 0 leaves it undivided.
func NewModel(cidr string, prefixLength int) (Model, error) {
	prefix, err := netip.ParsePrefix(cidr)
	if err != nil {
		return Model{}, fmt.Errorf("invalid CIDR: %w", err)
	}

	// Normalize to network address
	prefix = netip.PrefixFrom(prefix.Masked().Addr(), prefix.Bits())
	maxPrefixLength := prefix.Addr().BitLen()

	// Validate prefixLength if specified
	if prefixLength > 0 {
		if prefixLength <= prefix.Bits() {
			return Model{}, fmt.Errorf("target prefix length /%d must be longer than the network's /%d", prefixLength, prefix.Bits())
		}
		if prefixLength > maxPrefixLength {
			return Model{}, fmt.Errorf("target prefix length /%d exceeds maximum allowed /%d", prefixLength, maxPrefixLength)
		}
		// Dividing eagerly builds every Subnet, so apply the same limit as subnet.Network.Divide.
		if err := subnet.CheckSubnetLimit(prefix.Bits(), prefixLength); err != nil {
			return Model{}, err
		}
	}

	root := createSubnetNode(prefix, nil)

	// Divide to the target Prefix Length if specified
	if prefixLength > 0 {
		root.Divide(prefixLength)
	}

	m := Model{
		root:            root,
		cursor:          0,
		maxPrefixLength: maxPrefixLength,
		initialPrefix:   prefix.Bits(),
		scrollOffset:    0,
		help:            help.New(),
		keys:            defaultKeys,
	}
	m.updateRows()

	return m, nil
}

// Init implements tea.Model. It returns nil as no initial command is needed.
func (m Model) Init() tea.Cmd {
	return nil
}

// clearStatusMsg is a message type to clear the status.
type clearStatusMsg struct{}

// clearStatusAfter returns a command that clears status after delay.
func clearStatusAfter() tea.Cmd {
	return tea.Tick(time.Second*3, func(_ time.Time) tea.Msg {
		return clearStatusMsg{}
	})
}

// Update implements tea.Model. It handles keyboard input, window resize events,
// and status message clearing.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case clearStatusMsg:
		m.statusMsg = ""
		return m, nil

	case tea.KeyMsg:
		return m.handleKeyPress(msg)

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.help.Width = msg.Width
	}

	return m, nil
}

// handleKeyPress handles keyboard input.
func (m Model) handleKeyPress(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch {
	case key.Matches(msg, m.keys.Quit):
		return m, tea.Quit

	case key.Matches(msg, m.keys.Up):
		if m.cursor > 0 {
			m.cursor--
		}

	case key.Matches(msg, m.keys.Down):
		if m.cursor < len(m.rows)-1 {
			m.cursor++
		}

	case key.Matches(msg, m.keys.PageUp):
		viewportHeight := max(3, m.height-10)
		m.verticalScroll = max(0, m.verticalScroll-viewportHeight)
		m.cursor = max(0, m.cursor-viewportHeight)

	case key.Matches(msg, m.keys.PageDown):
		viewportHeight := max(3, m.height-10)
		m.verticalScroll += viewportHeight
		maxScroll := max(0, len(m.rows)-viewportHeight)
		m.verticalScroll = min(m.verticalScroll, maxScroll)
		m.cursor = min(m.cursor+viewportHeight, len(m.rows)-1)

	case key.Matches(msg, m.keys.Left):
		if m.scrollOffset > 0 {
			m.scrollOffset--
		}

	case key.Matches(msg, m.keys.Right):
		longestPrefixLength := m.getLongestPrefixLength()
		numCols := longestPrefixLength - m.initialPrefix + 1
		if m.scrollOffset < numCols-1 {
			m.scrollOffset++
		}

	case key.Matches(msg, m.keys.Split):
		if len(m.rows) > 0 && m.cursor < len(m.rows) {
			node := m.rows[m.cursor]
			if node.CIDR().Bits() < m.maxPrefixLength {
				m.pushUndo()
				node.Split()
				m.updateRows()
			}
		}

	case key.Matches(msg, m.keys.Join):
		if len(m.rows) > 0 && m.cursor < len(m.rows) {
			node := m.rows[m.cursor]
			if node.Parent != nil {
				m.pushUndo()
				node.Parent.Join()
				m.updateRows()
			}
		}

	case key.Matches(msg, m.keys.Undo):
		if m.undo() {
			m.statusMsg = "Undone"
		} else {
			m.statusMsg = "Nothing to undo"
		}
		return m, clearStatusAfter()

	case key.Matches(msg, m.keys.Redo):
		if m.redo() {
			m.statusMsg = "Redone"
		} else {
			m.statusMsg = "Nothing to redo"
		}
		return m, clearStatusAfter()

	case key.Matches(msg, m.keys.Export):
		m.statusMsg = "Press 'q' to quit and see JSON output"
		return m, clearStatusAfter()

	case key.Matches(msg, m.keys.Copy):
		jsonStr := m.exportJSON()
		encoded := base64.StdEncoding.EncodeToString([]byte(jsonStr))
		fmt.Printf("\033]52;c;%s\a", encoded)
		m.statusMsg = "✓ Copied to clipboard!"
		return m, clearStatusAfter()

	case key.Matches(msg, m.keys.Help):
		m.help.ShowAll = !m.help.ShowAll
	}

	return m, nil
}

// View implements tea.Model. It renders the TUI including the title,
// subnet table, status messages, and help text.
func (m Model) View() string {
	if m.width == 0 {
		return "Loading..."
	}

	var b strings.Builder

	// Title
	title := ui.TitleStyle.Render(fmt.Sprintf("🌐 Subnet Calculator - %s", m.root.CIDR().String()))
	b.WriteString(title)
	b.WriteString("\n\n")

	// Build the table
	table := m.renderTable()
	b.WriteString(table)
	b.WriteString("\n")

	// Status message
	if m.statusMsg != "" {
		b.WriteString(ui.StatusStyle.Render(m.statusMsg))
		b.WriteString("\n")
	}
	b.WriteString("\n")

	// Help
	b.WriteString(m.help.View(m.keys))

	return b.String()
}

// updateRows flattens the tree into visible leaf nodes.
func (m *Model) updateRows() {
	m.rows = nil
	collectLeaves(m.root, &m.rows)

	// Adjust cursor to valid bounds
	m.cursor = max(0, min(m.cursor, len(m.rows)-1))
}

// pushUndo saves the current state to the undo stack before a mutation.
// It clears the redo stack since new changes invalidate redo history.
// If the undo stack exceeds maxHistorySize, the oldest entry is dropped.
func (m *Model) pushUndo() {
	entry := historyEntry{
		root:           m.root.DeepCopy(nil),
		cursor:         m.cursor,
		scrollOffset:   m.scrollOffset,
		verticalScroll: m.verticalScroll,
	}
	m.undoStack = append(m.undoStack, entry)

	// Cap the undo stack size
	if len(m.undoStack) > maxHistorySize {
		m.undoStack = m.undoStack[1:]
	}

	// Clear redo stack on new mutation
	m.redoStack = nil
}

// undo reverts to the previous state from the undo stack.
// The current state is pushed to the redo stack before reverting.
// Returns true if undo was successful, false if nothing to undo.
func (m *Model) undo() bool {
	if len(m.undoStack) == 0 {
		return false
	}

	// Push current state to redo stack
	redoEntry := historyEntry{
		root:           m.root.DeepCopy(nil),
		cursor:         m.cursor,
		scrollOffset:   m.scrollOffset,
		verticalScroll: m.verticalScroll,
	}
	m.redoStack = append(m.redoStack, redoEntry)

	// Pop from undo stack and restore
	last := m.undoStack[len(m.undoStack)-1]
	m.undoStack = m.undoStack[:len(m.undoStack)-1]

	m.root = last.root
	m.cursor = last.cursor
	m.scrollOffset = last.scrollOffset
	m.verticalScroll = last.verticalScroll
	m.updateRows()

	return true
}

// redo reapplies a previously undone state from the redo stack.
// The current state is pushed to the undo stack before reapplying.
// Returns true if redo was successful, false if nothing to redo.
func (m *Model) redo() bool {
	if len(m.redoStack) == 0 {
		return false
	}

	// Push current state to undo stack
	undoEntry := historyEntry{
		root:           m.root.DeepCopy(nil),
		cursor:         m.cursor,
		scrollOffset:   m.scrollOffset,
		verticalScroll: m.verticalScroll,
	}
	m.undoStack = append(m.undoStack, undoEntry)

	// Pop from redo stack and restore
	last := m.redoStack[len(m.redoStack)-1]
	m.redoStack = m.redoStack[:len(m.redoStack)-1]

	m.root = last.root
	m.cursor = last.cursor
	m.scrollOffset = last.scrollOffset
	m.verticalScroll = last.verticalScroll
	m.updateRows()

	return true
}

// hasSplits returns true if any subnet has been split.
func (m *Model) hasSplits() bool {
	return m.root.IsSplit
}

// getLongestPrefixLength returns the longest Prefix Length of any leaf node.
func (m *Model) getLongestPrefixLength() int {
	longestPrefixLength := m.initialPrefix
	for _, row := range m.rows {
		if row.CIDR().Bits() > longestPrefixLength {
			longestPrefixLength = row.CIDR().Bits()
		}
	}
	return longestPrefixLength
}

// exportJSON returns the current state as JSON.
func (m *Model) exportJSON() string {
	json, err := m.root.ExportJSON()
	if err != nil {
		return fmt.Sprintf("Error: %v", err)
	}
	return json
}

// calculateColumnWidths determines optimal widths based on content and terminal width.
func (m *Model) calculateColumnWidths() columnWidths {
	minWidths := minColumnWidths()

	// Determine if IPv6 by checking root address
	isIPv6 := m.root.CIDR().Addr().Is6()

	// Calculate content-based widths
	var maxSubnet, maxMask, maxRange, maxRangeFirst, maxHostCount int

	for _, node := range m.rows {
		cidrLen := len(node.CIDR().String())
		if cidrLen > maxSubnet {
			maxSubnet = cidrLen
		}

		maskLen := len(node.SubnetMask().String())
		if maskLen > maxMask {
			maxMask = maskLen
		}

		networkAddr := node.CIDR().Masked().Addr()
		parts := formatRangeParts(node.FirstHostAddr().String(), node.LastHostAddr().String(), networkAddr.String())
		firstLen := len(parts.first)
		if firstLen > maxRangeFirst {
			maxRangeFirst = firstLen
		}
		// Total range length: first + " - " + last
		rangeLen := firstLen + 3 + len(parts.last)
		if rangeLen > maxRange {
			maxRange = rangeLen
		}

		hostCountStr := formatter.FormatNumber(node.HostCount())
		hostCountLen := len(hostCountStr)
		if hostCountLen > maxHostCount {
			maxHostCount = hostCountLen
		}
	}

	// Add padding (2 chars for spacing)
	maxSubnet += 2
	maxMask += 2
	maxRange += 2
	maxHostCount += 2

	// Apply minimums
	maxSubnet = max(maxSubnet, minWidths.subnet)
	maxMask = max(maxMask, minWidths.mask)
	maxRange = max(maxRange, minWidths.rangeCol)
	maxHostCount = max(maxHostCount, minWidths.hostCount)

	// Calculate split column width
	splitColWidth := minWidths.splitCol
	if isIPv6 {
		splitColWidth = 6 // /xxx for IPv6 prefixes up to /128
	}

	// Calculate total needed width
	mainWidth := maxSubnet + maxMask + maxRange + maxHostCount + 8
	hasSplits := m.hasSplits()
	longestPrefixLength := m.getLongestPrefixLength()
	numSplitLevels := 0
	if hasSplits {
		numSplitLevels = longestPrefixLength - m.initialPrefix + 1
	}
	splitWidth := numSplitLevels * splitColWidth

	totalNeeded := mainWidth + splitWidth

	// If terminal is wide enough, use calculated widths
	if totalNeeded <= m.width || m.width == 0 {
		return columnWidths{
			subnet:        maxSubnet,
			mask:          maxMask,
			rangeCol:      maxRange,
			rangeFirstMax: maxRangeFirst,
			hostCount:     maxHostCount,
			splitCol:      splitColWidth,
		}
	}

	// Terminal is too narrow - need to shrink columns proportionally
	availableMain := m.width - splitWidth - 8
	minTotal := minWidths.subnet + minWidths.mask + minWidths.rangeCol + minWidths.hostCount
	if availableMain < minTotal {
		return columnWidths{
			subnet:        minWidths.subnet,
			mask:          minWidths.mask,
			rangeCol:      minWidths.rangeCol,
			rangeFirstMax: maxRangeFirst,
			hostCount:     minWidths.hostCount,
			splitCol:      splitColWidth,
		}
	}

	// Distribute available space proportionally but respect minimums
	totalContent := maxSubnet + maxMask + maxRange + maxHostCount
	scale := float64(availableMain) / float64(totalContent)

	subnetW := max(int(float64(maxSubnet)*scale), minWidths.subnet)
	maskW := max(int(float64(maxMask)*scale), minWidths.mask)
	rangeW := max(int(float64(maxRange)*scale), minWidths.rangeCol)
	hostCountW := max(int(float64(maxHostCount)*scale), minWidths.hostCount)

	return columnWidths{
		subnet:        subnetW,
		mask:          maskW,
		rangeCol:      rangeW,
		rangeFirstMax: maxRangeFirst,
		hostCount:     hostCountW,
		splitCol:      splitColWidth,
	}
}

// Run starts the interactive TUI for the given CIDR.
// A non-zero prefixLength divides the Network into Subnets of that Prefix Length
// first; 0 leaves it undivided.
// When the user quits after pressing 'e' (export), the JSON representation is printed.
func Run(cidr string, prefixLength int) error {
	model, err := NewModel(cidr, prefixLength)
	if err != nil {
		return err
	}

	// Don't use alt screen so the final state is preserved when quitting
	p := tea.NewProgram(model)
	finalModel, err := p.Run()
	if err != nil {
		return err
	}

	// Print a newline to separate from the TUI output
	fmt.Println()

	// If user requested export, print JSON
	if m, ok := finalModel.(Model); ok {
		if m.statusMsg == "Press 'q' to quit and see JSON output" {
			fmt.Println(m.exportJSON())
		}
	}

	return nil
}
