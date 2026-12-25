package main

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	maxRequest   = 500
	contextTurns = 8
	maxToolCalls = 4
)

type controller struct {
	ollama  ollama
	dryRun  bool
	history [][]message
}

type turnResult struct {
	reply       string
	actions     []result
	generations []generationStats
	trace       []toolEvent
	err         error
}

type toolEvent struct {
	call    toolFunctionCall
	at      time.Time
	outcome string
}

const politePrefix = `^(?:(?:can you|could you|would you|please) )*`

var (
	missingAppName = regexp.MustCompile(politePrefix + `(?:open|launch) (?:(?:an|another|a different|some|the) )?(?:app|application)(?: please)?[.?!]*$`)
	actionRecap    = regexp.MustCompile(`^(?:what (?:did|have) you (?:just )?(?:do|done|change|run|open)|did you (?:actually )?(?:change|open|run|set|increase|decrease|mute|unmute))\b`)
	textQuestion   = regexp.MustCompile(politePrefix + `(?:what (?:is|are|does|was)|who (?:is|are|was)|why|define|explain|write|tell me about)\b`)
	statusQuestion = regexp.MustCompile(`\b(?:my|the|current|remaining) (?:battery|brightness|volume)\b`)
	// Retry only direct actions when the model returns prose in place of a call.
	actionRequest = regexp.MustCompile(politePrefix +
		`(?:(?:open|launch) .+|mute\b|unmute\b|dim\b|how much battery\b|battery (?:status|life|percentage)\b|` +
		`(?:current|check(?: the)?|what(?:'s| is)(?: the)?(?: current)?) (?:brightness|volume|battery)\b|` +
		`(?:turn|set|adjust|change|lower|raise|increase|decrease)\b.*\b(?:brightness|volume|screen)\b)`)
)

func (c *controller) handle(ctx context.Context, input string) turnResult {
	input = strings.TrimSpace(input)
	if input == "" || utf8.RuneCountInString(input) > maxRequest {
		return turnResult{err: fmt.Errorf("enter a message of 1 to %d characters", maxRequest)}
	}

	user := message{Role: "user", Content: input}
	normalized := strings.ToLower(strings.Join(strings.Fields(input), " "))
	if missingAppName.MatchString(normalized) {
		question := "Which app should I open?"
		c.remember([]message{user, {Role: "assistant", Content: question}})
		return turnResult{reply: question}
	}
	if c.dryRun && actionRecap.MatchString(normalized) {
		reply := "I only previewed tool calls in this session. No apps opened and no settings changed."
		c.remember([]message{user, {Role: "assistant", Content: reply}})
		return turnResult{reply: reply}
	}
	available := tools
	prompt := systemPrompt
	if isInstructionQuestion(normalized) ||
		(textQuestion.MatchString(normalized) && !actionRequest.MatchString(normalized) && !statusQuestion.MatchString(normalized)) {
		available = nil
		prompt = textPrompt
	}
	levels, err := explicitLevels(normalized)
	if err != nil {
		return turnResult{err: err}
	}

	var conversation []message
	for _, turn := range c.history {
		conversation = append(conversation, turn...)
	}
	conversation = append(conversation, user)
	reply, err := c.ollama.chat(ctx, prompt, conversation, available)
	if err != nil {
		return turnResult{err: err}
	}
	reply.stats.priorTurns = len(c.history)
	response := turnResult{generations: []generationStats{reply.stats}}
	if len(levels) > 0 {
		reply.ToolCalls, err = c.resolveLevels(ctx, levels, reply.ToolCalls, &response)
		if err != nil {
			response.err = err
			return response
		}
	} else if len(reply.ToolCalls) == 0 && len(available) > 0 && actionRequest.MatchString(normalized) {
		retry, err := c.ollama.chat(ctx, actionPrompt, []message{user}, available)
		if err != nil {
			response.err = err
			return response
		}
		reply = retry
		response.generations = append(response.generations, retry.stats)
		if len(reply.ToolCalls) == 0 {
			reply.Content = "I couldn’t select a tool for that request. Try naming the app or setting."
		}
	}

	if len(reply.ToolCalls) > maxToolCalls {
		reply.message = message{Role: "assistant", Content: fmt.Sprintf("Ask for up to %d actions at a time.", maxToolCalls)}
	}
	if len(reply.ToolCalls) == 0 {
		if reply.Content == "" {
			reply.Content = "I didn’t get a reply. Try again or use /help for examples."
		}
		c.remember([]message{user, reply.message})
		response.reply = reply.Content
		return response
	}

	// Display real results immediately. Keep them in the conversation so
	// Ollama can refer to what happened on the user's next turn.
	if len(levels) == 0 && len(reply.ToolCalls) == 1 {
		if err := checkAbsoluteLevel(normalized, &reply.ToolCalls[0]); err != nil {
			response.trace = append(response.trace, toolEvent{reply.ToolCalls[0].Function, time.Now(), "Rejected"})
			response.err = err
			return response
		}
	}
	reply.Content = ""
	history := []message{user, reply.message}
	var summary []string
	if c.dryRun {
		history = []message{user}
		summary = append(summary, "Dry run only. I previewed these tool calls. Nothing actually changed.")
	}
	for _, call := range reply.ToolCalls {
		var action result
		if ctx.Err() != nil {
			action.err = ctx.Err()
			response.err = ctx.Err()
		} else {
			event := toolEvent{call: call.Function, at: time.Now(), outcome: "Done"}
			action = execute(ctx, call, c.dryRun)
			if action.err != nil {
				event.outcome = "Error"
			} else if c.dryRun {
				event.outcome = "Preview"
			}
			response.actions = append(response.actions, action)
			response.trace = append(response.trace, event)
		}
		content := action.text
		if action.err != nil {
			content = "Tool error: " + action.err.Error()
		}
		summary = append(summary, cleanText(content))
		if !c.dryRun {
			history = append(history, message{
				Role: "tool", ToolName: call.Function.Name, ToolCallID: call.ID, Content: cleanText(content),
			})
		}
	}
	history = append(history, message{Role: "assistant", Content: strings.Join(summary, "\n")})
	c.remember(history)
	return response
}

func (c *controller) remember(turn []message) {
	c.history = append(c.history, turn)
	if len(c.history) > contextTurns {
		c.history = c.history[1:]
	}
}

func isInstructionQuestion(input string) bool {
	for _, prefix := range []string{"how can i ", "how do i ", "how to ", "explain how ", "do not ", "don't "} {
		if strings.HasPrefix(input, prefix) {
			return true
		}
	}
	return false
}
