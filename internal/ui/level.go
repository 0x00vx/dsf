package ui

import (
	"errors"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"dsf/internal/compress"
)

var availableLevels = []compress.Level{
	compress.Light,
	compress.Medium,
	compress.Strong,
}

// SelectCompressionLevel prompts for a level, defaulting to Medium.
func SelectCompressionLevel() (compress.Level, bool, error) {
	model := &levelPickerModel{cursor: 1}
	finalModel, err := tea.NewProgram(model).Run()
	if err != nil {
		if errors.Is(err, tea.ErrInterrupted) {
			return compress.Medium, true, nil
		}
		return compress.Medium, false, fmt.Errorf("run compression level menu: %w", err)
	}

	result, ok := finalModel.(*levelPickerModel)
	if !ok {
		return compress.Medium, false, fmt.Errorf("compression level menu returned unexpected model %T", finalModel)
	}
	if result.canceled {
		return compress.Medium, true, nil
	}
	if !result.confirmed {
		return compress.Medium, false, errors.New("compression level menu ended without confirmation")
	}
	return result.level, false, nil
}

type levelPickerModel struct {
	cursor    int
	level     compress.Level
	confirmed bool
	canceled  bool
}

func (m *levelPickerModel) Init() tea.Cmd {
	return nil
}

func (m *levelPickerModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if key, ok := msg.(tea.KeyPressMsg); ok {
		return m, m.handleKey(key.String())
	}
	return m, nil
}

func (m *levelPickerModel) handleKey(key string) tea.Cmd {
	switch key {
	case "up":
		if m.cursor > 0 {
			m.cursor--
		}
	case "down":
		if m.cursor < len(availableLevels)-1 {
			m.cursor++
		}
	case "enter":
		m.level = availableLevels[m.cursor]
		m.confirmed = true
		return tea.Quit
	case "esc", "ctrl+c":
		m.canceled = true
		return tea.Quit
	}
	return nil
}

func (m *levelPickerModel) View() tea.View {
	var view strings.Builder
	view.WriteString("Choose compression level (Medium is the default):\n\n")
	for i, level := range availableLevels {
		cursor := " "
		if i == m.cursor {
			cursor = ">"
		}
		fmt.Fprintf(&view, "%s %s\n", cursor, level)
	}
	view.WriteString("\nUse Up/Down to move, Enter to continue, Esc to cancel.")
	return tea.NewView(view.String())
}
