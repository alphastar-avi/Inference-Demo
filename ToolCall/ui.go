package main

import (
	"context"
	"errors"
	"strings"

	"charm.land/bubbles/v2/textinput"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

const (
	maxHistory = 50
	// Header, separator, two gaps, separator, input, footer.
	frameRows = 7
)

var examples = []string{
	"Can you open Safari?",
	"Turn the brightness down by 15%",
	"Set the volume to 35%",
	"How much battery is left?",
}

type activity struct {
	request string
	result  *result
}

type ui struct {
	ctx    context.Context
	app    controller
	input  textinput.Model
	log    viewport.Model
	cancel context.CancelFunc

	entries []activity
	history []string
	recall  int
	draft   string

	cols, rows int
	accent     lipgloss.Style
	muted      lipgloss.Style
	rule       lipgloss.Style
	failure    lipgloss.Style
}

func newUI(ctx context.Context, app controller) *ui {
	input := textinput.New()
	input.Prompt = "› "
	input.Placeholder = "Ask for a macOS action"
	input.CharLimit = maxRequest
	input.SetVirtualCursor(false)
	input.Focus()

	log := viewport.New()
	log.SoftWrap = true
	m := &ui{ctx: ctx, app: app, input: input, log: log}
	m.setColors(true)
	return m
}

func (m *ui) setColors(dark bool) {
	pick := lipgloss.LightDark(dark)
	m.accent = lipgloss.NewStyle().Foreground(pick(lipgloss.Color("#00756F"), lipgloss.Color("#61DBC6")))
	m.muted = lipgloss.NewStyle().Foreground(pick(lipgloss.Color("#58636C"), lipgloss.Color("#9AA7AF")))
	m.rule = lipgloss.NewStyle().Foreground(pick(lipgloss.Color("#B8C4CA"), lipgloss.Color("#425159")))
	m.failure = lipgloss.NewStyle().Foreground(pick(lipgloss.Color("#AE4229"), lipgloss.Color("#F4987B")))

	input := textinput.DefaultStyles(dark)
	input.Focused.Prompt = m.accent.Bold(true)
	input.Focused.Placeholder = m.muted
	input.Cursor.Color = m.accent.GetForeground()
	input.Cursor.Shape = tea.CursorBar
	m.input.SetStyles(input)
}

func (m *ui) Init() tea.Cmd { return tea.RequestBackgroundColor }

func (m *ui) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		atBottom := m.log.AtBottom()
		m.cols, m.rows = msg.Width, msg.Height
		m.input.SetWidth(max(1, m.contentWidth()-3))
		m.log.SetWidth(m.contentWidth())
		m.log.SetHeight(max(1, m.rows-frameRows))
		m.refresh(atBottom)
		return m, nil
	case tea.BackgroundColorMsg:
		m.setColors(msg.IsDark())
		m.refresh(m.log.AtBottom())
		return m, nil
	case result:
		m.cancel()
		m.cancel = nil
		if errors.Is(msg.err, context.Canceled) {
			msg.err = nil
			msg.text = "Request canceled."
		}
		m.entries[len(m.entries)-1].result = &msg
		m.refresh(true)
		return m, nil
	case tea.KeyPressMsg:
		switch msg.String() {
		case "ctrl+c":
			if m.cancel != nil {
				m.cancel()
				return m, nil
			}
			return m, tea.Quit
		case "ctrl+d":
			if m.input.Value() == "" && m.cancel == nil {
				return m, tea.Quit
			}
		case "enter":
			if m.cancel == nil {
				return m, m.submit()
			}
			return m, nil
		case "up", "down":
			m.recallRequest(msg.String() == "up")
			return m, nil
		case "pgup", "pgdown":
			m.log, _ = m.log.Update(msg)
			return m, nil
		}
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	return m, cmd
}

func (m *ui) submit() tea.Cmd {
	request := strings.TrimSpace(m.input.Value())
	if request == "" {
		return nil
	}
	m.input.Reset()
	if len(m.history) == 0 || m.history[len(m.history)-1] != request {
		m.history = append(m.history, request)
		if len(m.history) > maxHistory {
			m.history = m.history[1:]
		}
	}
	m.recall, m.draft = len(m.history), ""
	switch request {
	case "/quit":
		return tea.Quit
	case "/clear":
		m.entries = nil
		m.refresh(true)
		return nil
	case "/help":
		m.appendEntry(activity{request, &result{text: strings.Join(examples, "\n") +
			"\n\n/clear clears activity. /quit exits.\nUp/Down recalls requests. Page Up/Down scrolls activity."}})
		return nil
	}

	if strings.HasPrefix(request, "/") {
		m.appendEntry(activity{request, &result{err: errors.New("unknown command. Try /help")}})
		return nil
	}
	ctx, cancel := context.WithCancel(m.ctx)
	m.cancel = cancel
	m.appendEntry(activity{request: request})
	return func() tea.Msg { return m.app.handle(ctx, request) }
}

func (m *ui) recallRequest(earlier bool) {
	if len(m.history) == 0 {
		return
	}
	if earlier {
		if m.recall == len(m.history) {
			m.draft = m.input.Value()
		}
		m.recall = max(0, m.recall-1)
	} else if m.recall < len(m.history) {
		m.recall++
	} else {
		return
	}

	if m.recall == len(m.history) {
		m.input.SetValue(m.draft)
	} else {
		m.input.SetValue(m.history[m.recall])
	}
	m.input.CursorEnd()
}

func (m *ui) appendEntry(entry activity) {
	m.entries = append(m.entries, entry)
	if len(m.entries) > maxHistory {
		m.entries = m.entries[1:]
	}
	m.refresh(true)
}

func (m *ui) refresh(bottom bool) {
	if len(m.entries) == 0 {
		content := m.accent.Bold(true).Render("Try a request") + "\n\n  " +
			strings.Join(examples, "\n  ")
		m.log.SetContent(content)
		m.log.GotoTop()
		return
	}

	var lines []string
	for _, entry := range m.entries {
		lines = append(lines, m.accent.Render("› ")+cleanText(entry.request))
		if r := entry.result; r != nil {
			label, body := r.tool, r.text
			if r.err != nil {
				label = m.failure.Bold(true).Render("Error")
				body = r.err.Error()
			} else if m.app.dryRun {
				label = ""
			} else {
				label = m.muted.Render(label)
			}
			if label != "" {
				lines = append(lines, "  "+label)
			}
			lines = append(lines, "  "+strings.ReplaceAll(cleanText(body), "\n", "\n  "), "")
		}
	}
	m.log.SetContent(strings.Join(lines, "\n"))
	if bottom {
		m.log.GotoBottom()
	}
}

func (m *ui) contentWidth() int {
	return min(94, max(1, m.cols-4))
}

func (m *ui) View() tea.View {
	if m.cols < 32 || m.rows < 11 {
		view := tea.NewView("ToolCall\n\nResize to at least 32 × 11.")
		view.AltScreen = true
		return view
	}

	width := m.contentWidth()
	margin := (m.cols - width) / 2
	model := "Ollama / " + cleanText(m.app.ollama.model)
	title := m.accent.Bold(true).Render("ToolCall")
	if m.app.dryRun {
		title += "  " + m.muted.Render("Dry run")
	}
	header := align(width, title, m.muted.Render(model))
	rule := m.rule.Render(strings.Repeat("─", width))

	status := "Enter run"
	keys := "/help  ·  Ctrl+C quit"
	if m.cancel != nil {
		status = "Working…"
		keys = "Ctrl+C cancel"
	}
	if width >= 68 && m.cancel == nil {
		keys = "↑↓ history  ·  /help  ·  Ctrl+C quit"
	}
	footer := align(width, m.muted.Render(status), m.muted.Render(keys))
	content := strings.Join([]string{header, rule, "", m.log.View(), "", rule, m.input.View(), footer}, "\n")
	padding := strings.Repeat(" ", margin)
	view := tea.NewView(padding + strings.ReplaceAll(content, "\n", "\n"+padding))
	view.AltScreen = true
	view.Cursor = m.input.Cursor()
	if view.Cursor != nil {
		view.Cursor.X += margin
		view.Cursor.Y = m.rows - 2
	}
	return view
}

func align(width int, left, right string) string {
	gap := width - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 2 {
		return left
	}
	return left + strings.Repeat(" ", gap) + right
}
