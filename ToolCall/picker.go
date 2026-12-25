package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// Two header rows and a gap precede the picker. Its heading and a gap precede the list.
const modelListTop = 5

type modelPicker struct {
	open        bool
	loading     bool
	query       int
	selected    int
	models      []localModel
	unavailable int
	err         error
}

type modelsLoaded struct {
	query       int
	models      []localModel
	unavailable int
	err         error
}

func (m *ui) openModelPicker() tea.Cmd {
	query := m.picker.query + 1
	m.picker = modelPicker{open: true, loading: true, query: query}
	client := m.app.ollama
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(m.ctx, 8*time.Second)
		defer cancel()
		models, unavailable, err := client.localToolModels(ctx)
		return modelsLoaded{query, models, unavailable, err}
	}
}

func (m *ui) loadPicker(msg modelsLoaded) {
	if !m.picker.open || m.picker.query != msg.query {
		return
	}
	m.picker.loading = false
	m.picker.models, m.picker.unavailable, m.picker.err = msg.models, msg.unavailable, msg.err
	for i, model := range m.picker.models {
		if model.Name == m.app.ollama.model {
			m.picker.selected = i
			break
		}
	}
}

func (m *ui) pickModel(index int) {
	if index < 0 || index >= len(m.picker.models) {
		return
	}
	model := m.picker.models[index]
	m.thinkingAvailable = &model.Thinking
	if m.app.ollama.model != model.Name {
		m.app.ollama.model = model.Name
		m.lastReply = nil
	}
	if !model.Thinking {
		m.app.ollama.think = false
	}
	m.picker.open = false
}

func (m *ui) updatePicker(msg tea.Msg) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch msg.String() {
		case "esc", "ctrl+c":
			m.picker.open = false
		case "up":
			m.picker.selected = max(0, m.picker.selected-1)
		case "down":
			m.picker.selected = min(max(0, len(m.picker.models)-1), m.picker.selected+1)
		case "enter":
			m.pickModel(m.picker.selected)
		}
	case tea.MouseClickMsg:
		width := m.contentWidth()
		margin := (m.cols - width) / 2
		start, end := m.modelRows()
		row := start + msg.Y - modelListTop
		if msg.Button == tea.MouseLeft && msg.X >= margin && msg.X < margin+width && row >= start && row < end {
			m.pickModel(row)
		}
	}
}

func (m *ui) modelRows() (int, int) {
	count := max(1, m.log.Height()-3)
	start := max(0, m.picker.selected-count+1)
	return start, min(start+count, len(m.picker.models))
}

func (m *ui) pickerView() string {
	width, height := m.contentWidth(), m.log.Height()
	lines := []string{m.accent.Bold(true).Render("Local models with tool support"), ""}
	switch {
	case m.picker.loading:
		lines = append(lines, m.muted.Render("Checking installed models…"))
	case m.picker.err != nil:
		lines = append(lines, m.errorLine(m.picker.err))
	case len(m.picker.models) == 0:
		lines = append(lines, "No installed models reported tool support. Chat-only and cloud models are excluded.")
	default:
		start, end := m.modelRows()
		for i := start; i < end; i++ {
			model := m.picker.models[i]
			label := "  " + cleanText(model.Name)
			if i == m.picker.selected {
				label = m.accent.Bold(true).Render("› " + cleanText(model.Name))
			}
			detail := m.modelDetail(model)
			lines = append(lines, lipgloss.NewStyle().MaxWidth(width).Render(align(width, label, m.muted.Render(detail))))
		}
	}
	if m.picker.unavailable > 0 {
		lines = append(lines, "", m.muted.Render(fmt.Sprintf("Metadata unavailable for %d installed model(s)", m.picker.unavailable)))
	}
	return lipgloss.NewStyle().Width(width).Height(height).MaxHeight(height).Render(strings.Join(lines, "\n"))
}

func (m *ui) modelDetail(model localModel) string {
	var detail []string
	if model.Name == m.app.ollama.model {
		detail = append(detail, "Current")
	}
	if model.Thinking {
		detail = append(detail, "Thinking")
	}
	switch {
	case model.Size >= 1e9:
		detail = append(detail, fmt.Sprintf("%.1f GB", float64(model.Size)/1e9))
	case model.Size > 0:
		detail = append(detail, fmt.Sprintf("%.0f MB", float64(model.Size)/1e6))
	}
	return strings.Join(detail, "  ·  ")
}
