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
	"What can you do?",
	"Can you open " + exampleApp() + "?",
	"Turn up the brightness and open Calculator",
	"Set the volume to 35%",
	"How much battery is left?",
}

type activity struct {
	request string
	result  *turnResult
}

type ui struct {
	ctx    context.Context
	app    controller
	input  textinput.Model
	log    viewport.Model
	cancel context.CancelFunc

	entries           []activity
	history           []string
	recall            int
	draft             string
	showTrace         bool
	lastReply         *turnResult
	toolTrace         []toolEvent
	savedTurns        int
	picker            modelPicker
	thinkingAvailable *bool

	cols, rows int
	accent     lipgloss.Style
	muted      lipgloss.Style
	rule       lipgloss.Style
	failure    lipgloss.Style
}

func newUI(ctx context.Context, app controller) *ui {
	input := textinput.New()
	input.Prompt = "› "
	input.Placeholder = "Message ToolCall"
	input.CharLimit = maxRequest
	input.SetVirtualCursor(false)
	input.Focus()

	log := viewport.New()
	log.SoftWrap = true
	m := &ui{ctx: ctx, app: app, input: input, log: log, showTrace: true}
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
		m.cols, m.rows = msg.Width, msg.Height
		m.resize()
		return m, nil
	case tea.BackgroundColorMsg:
		m.setColors(msg.IsDark())
		m.refresh(m.log.AtBottom())
		return m, nil
	case modelsLoaded:
		m.loadPicker(msg)
		return m, nil
	case turnResult:
		m.cancel()
		m.cancel = nil
		if errors.Is(msg.err, context.Canceled) {
			msg.err = nil
			msg.reply = "Request canceled."
		}
		m.entries[len(m.entries)-1].result = &msg
		m.lastReply = &msg
		m.savedTurns = len(m.app.history)
		m.toolTrace = append(m.toolTrace, msg.trace...)
		if len(m.toolTrace) > 4 {
			m.toolTrace = m.toolTrace[len(m.toolTrace)-4:]
		}
		m.refresh(true)
		return m, nil
	case tea.KeyPressMsg:
		if m.picker.open {
			m.updatePicker(msg)
			return m, nil
		}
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
	case tea.MouseClickMsg:
		if m.picker.open {
			m.updatePicker(msg)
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
		m.app.history = nil
		m.lastReply = nil
		m.toolTrace = nil
		m.savedTurns = 0
		m.refresh(true)
		return nil
	case "/trace":
		m.showTrace = !m.showTrace
		m.resize()
		return nil
	case "/trace-thinking":
		text := "Thinking is unavailable for this model."
		if m.thinkingAvailable == nil || *m.thinkingAvailable {
			m.app.ollama.think = !m.app.ollama.think
			text = "Thinking off for the next request."
			if m.app.ollama.think {
				text = "Thinking on for the next request."
			}
		}
		m.appendEntry(activity{request, &turnResult{reply: text}})
		return nil
	case "/model":
		return m.openModelPicker()
	case "/help":
		m.appendEntry(activity{request, &turnResult{reply: strings.Join(examples, "\n") +
			"\n\n/model opens the local model picker. /trace-thinking toggles thinking.\n/trace toggles the panel at 80 columns or wider.\n/clear starts a new conversation. /quit exits.\nUp/Down recalls messages. Page Up/Down scrolls."}})
		return nil
	}

	if strings.HasPrefix(request, "/") {
		m.appendEntry(activity{request, &turnResult{err: errors.New("unknown command. Try /help")}})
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
		content := m.accent.Bold(true).Render("Try a message") + "\n\n  " +
			strings.Join(examples, "\n  ")
		m.log.SetContent(content)
		m.log.GotoTop()
		return
	}

	var lines []string
	for _, entry := range m.entries {
		lines = append(lines, m.accent.Render("› ")+cleanText(entry.request))
		turn := entry.result
		if turn == nil {
			continue
		}
		for _, action := range turn.actions {
			if action.err != nil {
				lines = append(lines, m.errorLine(action.err))
				continue
			}
			if !m.app.dryRun {
				lines = append(lines, "  "+m.muted.Render(action.tool))
			}
			lines = append(lines, m.indent(action.text))
		}
		if turn.err != nil {
			lines = append(lines, m.errorLine(turn.err))
		}
		if turn.reply != "" {
			lines = append(lines, m.indent(turn.reply))
		}
		lines = append(lines, "")
	}
	m.log.SetContent(strings.Join(lines, "\n"))
	if bottom {
		m.log.GotoBottom()
	}
}

func (m *ui) errorLine(err error) string {
	return "  " + m.failure.Bold(true).Render("Error") + "  " + cleanText(err.Error())
}

func (m *ui) indent(text string) string {
	wrapped := lipgloss.Wrap(cleanText(text), max(1, m.chatWidth()-2), "")
	return "  " + strings.ReplaceAll(wrapped, "\n", "\n  ")
}

func (m *ui) contentWidth() int {
	width := 94
	if m.traceVisible() {
		width += traceWidth + traceDividerWidth
	}
	return min(width, max(1, m.cols-4))
}

func (m *ui) chatWidth() int {
	if m.traceVisible() {
		return m.contentWidth() - traceWidth - traceDividerWidth
	}
	return m.contentWidth()
}

func (m *ui) resize() {
	atBottom := m.log.AtBottom()
	m.input.SetWidth(max(1, m.contentWidth()-3))
	m.log.SetWidth(m.chatWidth())
	m.log.SetHeight(max(1, m.rows-frameRows))
	m.refresh(atBottom)
}

func (m *ui) View() tea.View {
	if m.cols < 32 || m.rows < 11 {
		view := tea.NewView("ToolCall\n\nResize to at least 32 × 11.")
		view.AltScreen = true
		return view
	}

	width := m.contentWidth()
	margin := (m.cols - width) / 2
	model := "Local Ollama / " + cleanText(m.app.ollama.model)
	title := m.accent.Bold(true).Render("ToolCall") + "  " + m.muted.Render(platformName())
	if m.app.dryRun {
		title += "  " + m.muted.Render("Dry run")
	}
	header := align(width, title, m.muted.Render(model))
	rule := m.rule.Render(strings.Repeat("─", width))

	status := "Enter send"
	keys := "/help  ·  Ctrl+C quit"
	if m.cancel != nil {
		status = "Working…"
		keys = "Ctrl+C cancel"
	}
	if width >= 68 && m.cancel == nil {
		keys = "↑↓ history  ·  /model  ·  /trace  ·  /help  ·  Ctrl+C quit"
	}
	body := m.log.View()
	input := m.input.View()
	if m.picker.open {
		body = m.pickerView()
		input = ""
		status, keys = "Click or Enter to select", "↑↓ move  ·  Esc back"
	} else if m.traceVisible() {
		divider := m.rule.Render(strings.TrimSuffix(strings.Repeat(" │ \n", m.log.Height()), "\n"))
		body = lipgloss.JoinHorizontal(lipgloss.Top, body, divider, m.traceView())
	}
	footer := align(width, m.muted.Render(status), m.muted.Render(keys))
	content := strings.Join([]string{header, rule, "", body, "", rule, input, footer}, "\n")
	padding := strings.Repeat(" ", margin)
	view := tea.NewView(padding + strings.ReplaceAll(content, "\n", "\n"+padding))
	view.AltScreen = true
	if m.picker.open {
		view.MouseMode = tea.MouseModeCellMotion
		return view
	}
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
