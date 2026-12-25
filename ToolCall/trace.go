package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
)

const (
	traceWidth        = 30
	traceDividerWidth = 3
)

func (m *ui) traceVisible() bool {
	return m.showTrace && m.cols >= 80
}

func (m *ui) traceView() string {
	thinking := "Thinking off"
	if m.app.ollama.think {
		thinking = "Thinking on"
	}
	lines := []string{
		align(traceWidth, m.accent.Bold(true).Render("Trace"), m.muted.Render("/trace")),
		m.muted.Render(thinking),
		m.traceMetric("Saved turns", fmt.Sprintf("%d / %d", m.savedTurns, contextTurns)),
		"",
	}
	switch {
	case m.lastReply == nil:
		lines = append(lines, m.traceMetric("Context window", fmt.Sprintf("%d tokens", contextWindow)))
		lines = append(lines, m.muted.Render("Waiting for a message"))
	case len(m.lastReply.generations) == 0:
		if m.lastReply.err == nil {
			lines = append(lines, m.muted.Render("Local reply"))
		} else {
			lines = append(lines, m.muted.Render("No Ollama timing"))
		}
	default:
		count := len(m.lastReply.generations)
		s := m.lastReply.generations[count-1]
		if count > 1 {
			lines = append(lines, m.muted.Render(fmt.Sprintf("Latest of %d Ollama calls", count)))
		}
		if s.thinking != m.app.ollama.think {
			lines = append(lines, m.muted.Render("Timing from prior mode"))
		}
		lines = append(lines,
			m.traceMetric("Prompt / context", fmt.Sprintf("%d / %d", s.promptTokens, contextWindow)),
			m.traceMetric("Prior turns sent", fmt.Sprintf("%d / %d", s.priorTurns, contextTurns)),
		)
		lines = append(lines, m.traceMetric("TTFT", formatTiming(s.firstOutput)))
		if s.firstReply != s.firstOutput {
			lines = append(lines, m.traceMetric("First reply", formatTiming(s.firstReply)))
		}
		lines = append(lines,
			m.traceMetric("Decode / token", formatTiming(s.meanTokenTime())),
			m.traceMetric("Generated", fmt.Sprintf("%d tokens", s.tokens)),
			m.traceMetric("Load", formatTiming(s.load)),
			m.traceMetric("Total", formatTiming(s.elapsed)),
		)
	}

	if len(m.toolTrace) > 0 {
		lines = append(lines, "", m.rule.Render(strings.Repeat("─", traceWidth)), "")
	}
	for _, event := range m.toolTrace {
		lines = append(lines, m.traceMetric(event.at.Format("15:04:05.000"), event.outcome))
		lines = append(lines, lipgloss.Wrap(cleanText(event.call.Name), traceWidth, ""))
		var args bytes.Buffer
		if err := json.Compact(&args, event.call.Arguments); err == nil {
			lines = append(lines, m.muted.Render(lipgloss.Wrap(cleanText(args.String()), traceWidth, "")))
		}
		lines = append(lines, "")
	}

	return lipgloss.NewStyle().Width(traceWidth).MaxHeight(m.log.Height()).Render(strings.Join(lines, "\n"))
}

func (m *ui) traceMetric(label, value string) string {
	return align(traceWidth, m.muted.Render(label), value)
}

func formatTiming(duration time.Duration) string {
	switch {
	case duration <= 0:
		return "—"
	case duration < time.Second:
		return fmt.Sprintf("%.1f ms", float64(duration)/float64(time.Millisecond))
	default:
		return fmt.Sprintf("%.2f s", duration.Seconds())
	}
}
