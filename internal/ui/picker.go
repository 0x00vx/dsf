package ui

import (
	"errors"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
)

const defaultTerminalHeight = 24

// SelectFiles displays a keyboard-driven file picker.
// The canceled result is true when the user presses Esc or Ctrl+C.
func SelectFiles(files []File) ([]File, bool, error) {
	if len(files) == 0 {
		return nil, false, nil
	}

	model := newPickerModel(files)
	finalModel, err := tea.NewProgram(model).Run()
	if err != nil {
		if errors.Is(err, tea.ErrInterrupted) {
			return nil, true, nil
		}
		return nil, false, fmt.Errorf("run file selection menu: %w", err)
	}

	result, ok := finalModel.(*pickerModel)
	if !ok {
		return nil, false, fmt.Errorf("file selection returned unexpected model %T", finalModel)
	}
	if result.canceled {
		return nil, true, nil
	}
	if !result.confirmed {
		return nil, false, errors.New("file selection ended without confirmation")
	}
	return result.selectedFiles(), false, nil
}

type pickerModel struct {
	files     []File
	cursor    int
	selected  map[int]struct{}
	height    int
	status    string
	confirmed bool
	canceled  bool
}

func newPickerModel(files []File) *pickerModel {
	return &pickerModel{
		files:    files,
		selected: make(map[int]struct{}),
		height:   defaultTerminalHeight,
	}
}

func (m *pickerModel) Init() tea.Cmd {
	return nil
}

func (m *pickerModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.height = msg.Height
	case tea.KeyPressMsg:
		return m, m.handleKey(msg.String())
	}
	return m, nil
}

func (m *pickerModel) handleKey(key string) tea.Cmd {
	m.status = ""
	switch key {
	case "up":
		if m.cursor > 0 {
			m.cursor--
		}
	case "down":
		if m.cursor < len(m.files)-1 {
			m.cursor++
		}
	case "space", " ":
		m.toggleCurrent()
	case "a":
		m.toggleAll()
	case "enter":
		if len(m.selected) == 0 {
			m.status = "Select at least one supported file to continue."
			return nil
		}
		m.confirmed = true
		return tea.Quit
	case "esc", "ctrl+c":
		m.canceled = true
		return tea.Quit
	}
	return nil
}

func (m *pickerModel) toggleCurrent() {
	if len(m.files) == 0 || !m.files[m.cursor].Supported {
		return
	}
	if _, selected := m.selected[m.cursor]; selected {
		delete(m.selected, m.cursor)
		return
	}
	m.selected[m.cursor] = struct{}{}
}

func (m *pickerModel) toggleAll() {
	selectableCount := 0
	for _, file := range m.files {
		if file.Supported {
			selectableCount++
		}
	}
	if selectableCount == 0 {
		return
	}
	if len(m.selected) == selectableCount {
		clear(m.selected)
		return
	}
	for i, file := range m.files {
		if file.Supported {
			m.selected[i] = struct{}{}
		}
	}
}

func (m *pickerModel) selectedFiles() []File {
	files := make([]File, 0, len(m.selected))
	for i, file := range m.files {
		if _, selected := m.selected[i]; selected {
			files = append(files, file)
		}
	}
	return files
}

func (m *pickerModel) View() tea.View {
	var view strings.Builder
	view.WriteString("Select files in this folder\n")
	view.WriteString("Use Up/Down to move, Space to select, a to select all, Enter to continue, Esc to cancel.\n\n")

	rows := m.visibleRows()
	start := 0
	if m.cursor >= rows {
		start = m.cursor - rows + 1
	}
	end := start + rows
	if end > len(m.files) {
		end = len(m.files)
	}
	if start > 0 {
		view.WriteString("  ... more files above ...\n")
	}
	for i := start; i < end; i++ {
		file := m.files[i]
		cursor := " "
		if i == m.cursor {
			cursor = ">"
		}
		selection := " "
		if _, selected := m.selected[i]; selected {
			selection = "x"
		}
		status := ""
		if !file.Supported {
			status = " [unsupported]"
		}
		fmt.Fprintf(&view, "%s [%s] %3d. %-8s %-7s %s%s\n",
			cursor, selection, i+1, file.Type, formatSize(file.Size), file.Name, status)
	}
	if end < len(m.files) {
		view.WriteString("  ... more files below ...\n")
	}
	fmt.Fprintf(&view, "\nSelected: %d", len(m.selected))
	if m.status != "" {
		fmt.Fprintf(&view, "\n%s", m.status)
	}

	return tea.NewView(view.String())
}

func (m *pickerModel) visibleRows() int {
	rows := m.height - 8
	if rows < 1 {
		return 1
	}
	return rows
}
