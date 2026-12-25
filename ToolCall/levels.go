package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
)

var (
	levelJoin   = regexp.MustCompile(`,? (?:and then|and|then) `)
	levelClause = regexp.MustCompile(politePrefix +
		`(set|increase|raise|decrease|lower|turn)(?: (up|down))? (?:the )?(volume|brightness)(?: (up|down))? ` +
		`(?:(by|to) )?(-?[0-9]+)\s*%[.?!]?$`)
)

type levelRequest struct {
	name string
	args levelArgs
}

// Recognize complete requests with explicit percentages. Leave other wording,
// mixed app requests, and repeated changes to the same setting to the model.
func explicitLevels(input string) ([]levelRequest, error) {
	var requests []levelRequest
	seen := make(map[string]bool)
	for _, clause := range levelJoin.Split(input, -1) {
		m := levelClause.FindStringSubmatch(clause)
		if m == nil || seen[m[3]] {
			return nil, nil
		}
		var action string
		switch {
		case m[5] == "to" || m[1] == "set":
			action = "set"
		case m[2] != "":
			action = m[2]
		case m[4] != "":
			action = m[4]
		case m[1] == "increase" || m[1] == "raise":
			action = "up"
		case m[1] == "decrease" || m[1] == "lower":
			action = "down"
		default:
			return nil, nil
		}
		if m[1] == "set" && m[5] == "by" || (m[2] != "" && m[4] != "") {
			return nil, nil
		}
		percent, err := strconv.Atoi(m[6])
		if err != nil || percent < 0 || percent > 100 {
			return nil, errors.New("percentage must be from 0 to 100")
		}
		seen[m[3]] = true
		requests = append(requests, levelRequest{m[3], levelArgs{Action: action, Percent: &percent}})
	}
	return requests, nil
}

func (r levelRequest) matchingCall(calls []toolCall) (toolCall, bool) {
	for _, call := range calls {
		var args levelArgs
		if call.Function.Name != r.name || decodeArgs(call.Function.Arguments, &args) != nil {
			continue
		}
		if (args.Action != "" && args.Action != r.args.Action) ||
			(args.Percent != nil && *args.Percent != *r.args.Percent) {
			continue
		}
		if args.Action == "" || args.Percent == nil {
			call.Function.Arguments, _ = json.Marshal(r.args)
		}
		return call, true
	}
	return toolCall{}, false
}

func (r levelRequest) canonical() string {
	if r.args.Action == "set" {
		return fmt.Sprintf("Set the %s to %d%%.", r.name, *r.args.Percent)
	}
	return fmt.Sprintf("Turn the %s %s by %d%%.", r.name, r.args.Action, *r.args.Percent)
}

// Check the full group before executing anything. Ask the model again only for
// a setting whose tool call was missing or contradicted the explicit request.
func (c *controller) resolveLevels(ctx context.Context, requests []levelRequest, first []toolCall, out *turnResult) ([]toolCall, error) {
	var calls []toolCall
	for _, request := range requests {
		call, ok := request.matchingCall(first)
		if !ok {
			prompt := actionPrompt + " A level tool needs an action and a percent. Use set for an exact target, and up or down for a relative step."
			user := message{Role: "user", Content: request.canonical()}
			retry, err := c.ollama.chat(ctx, prompt, []message{user}, tools)
			if err != nil {
				return nil, err
			}
			out.generations = append(out.generations, retry.stats)
			call, ok = request.matchingCall(retry.ToolCalls)
			if !ok {
				return nil, fmt.Errorf("Ollama did not return a matching tool call for %q", user.Content)
			}
		}
		calls = append(calls, call)
	}
	return calls, nil
}
