package ui

import (
	"errors"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"dsf/internal/compress"
)

var availableMaxDimensions = []compress.MaxDimension{
	compress.KeepOriginalSize,
	compress.MaxDimension1920,
	compress.MaxDimension1280,
}

// SelectMaxDimension prompts for the longest image edge, defaulting to original size.
func SelectMaxDimension() (compress.MaxDimension, bool, error) {
	model := &maxDimensionPickerModel{}
	finalModel, err := tea.NewProgram(model).Run()
	if err != nil {
		if errors.Is(err, tea.ErrInterrupted) {
			return compress.KeepOriginalSize, true, nil
		}
		return compress.KeepOriginalSize, false, fmt.Errorf("run image size menu: %w", err)
	}

	result, ok := finalModel.(*maxDimensionPickerModel)
	if !ok {
		return compress.KeepOriginalSize, false, fmt.Errorf("image size menu returned unexpected model %T", finalModel)
	}
	if result.canceled {
		return compress.KeepOriginalSize, true, nil
	}
	if !result.confirmed {
		return compress.KeepOriginalSize, false, errors.New("image size menu ended without confirmation")
	}
	return result.maxDimension, false, nil
}

type maxDimensionPickerModel struct {
	cursor       int
	maxDimension compress.MaxDimension
	confirmed    bool
	canceled     bool
}

func (m *maxDimensionPickerModel) Init() tea.Cmd {
	return nil
}

func (m *maxDimensionPickerModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if key, ok := msg.(tea.KeyPressMsg); ok {
		return m, m.handleKey(key.String())
	}
	return m, nil
}

func (m *maxDimensionPickerModel) handleKey(key string) tea.Cmd {
	switch key {
	case "up":
		if m.cursor > 0 {
			m.cursor--
		}
	case "down":
		if m.cursor < len(availableMaxDimensions)-1 {
			m.cursor++
		}
	case "enter":
		m.maxDimension = availableMaxDimensions[m.cursor]
		m.confirmed = true
		return tea.Quit
	case "esc", "ctrl+c":
		m.canceled = true
		return tea.Quit
	}
	return nil
}

func (m *maxDimensionPickerModel) View() tea.View {
	var view strings.Builder
	view.WriteString("Choose maximum image width or height (original size is the default):\n\n")
	for i, maxDimension := range availableMaxDimensions {
		cursor := " "
		if i == m.cursor {
			cursor = ">"
		}
		label := "Keep original size"
		if maxDimension != compress.KeepOriginalSize {
			label = fmt.Sprintf("Maximum %d px", maxDimension)
		}
		fmt.Fprintf(&view, "%s %s\n", cursor, label)
	}
	view.WriteString("\nUse Up/Down to move, Enter to continue, Esc to cancel.")
	return tea.NewView(view.String())
}
