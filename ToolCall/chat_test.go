package main

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

type chatTransport func(*http.Request) (*http.Response, error)

func (f chatTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestConversationKeepsDryRunResults(t *testing.T) {
	app := controller{ollama: newOllama("qwen3:0.6b"), dryRun: true}
	requests := 0
	app.ollama.client.Transport = chatTransport(func(req *http.Request) (*http.Response, error) {
		requests++
		var body struct {
			Messages []message `json:"messages"`
		}
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}

		var reply testResponse
		switch requests {
		case 1:
			reply = `{"message":{"content":"Hi! What can I help with?"},"done":true}`
		case 2:
			if len(body.Messages) != 4 || body.Messages[2].Content != "Hi! What can I help with?" {
				t.Fatalf("expected the greeting in the conversation, got %+v", body.Messages)
			}
			reply = `{"message":{"tool_calls":[{"function":{"name":"brightness","arguments":{"action":"up"}}},{"function":{"name":"open_app","arguments":{"name":"Calculator"}}}]},"done":true}`
		case 3:
			if len(body.Messages) != 6 ||
				body.Messages[4].Role != "assistant" ||
				!strings.Contains(body.Messages[4].Content, "Nothing actually changed.\nbrightness {\"action\":\"up\"}\nopen_app {\"name\":\"Calculator\"}") {
				t.Fatalf("expected both dry-run tool results in order, got %+v", body.Messages)
			}
			reply = `{"message":{"content":"I previewed raising the brightness and opening Calculator."},"done":true}`
		default:
			t.Fatal("unexpected extra chat request")
		}
		return reply.RoundTrip(req)
	})

	ctx := context.Background()
	if got := app.handle(ctx, "Hi"); got.reply != "Hi! What can I help with?" || got.err != nil {
		t.Fatalf("greeting: %+v", got)
	}
	got := app.handle(ctx, "Turn up the brightness and open Calculator")
	if got.err != nil || len(got.actions) != 2 || got.actions[0].tool != "brightness" || got.actions[1].tool != "open_app" {
		t.Fatalf("two-tool response: %+v", got)
	}
	if got := app.handle(ctx, "What would those tool calls do?"); got.reply != "I previewed raising the brightness and opening Calculator." || got.err != nil {
		t.Fatalf("follow-up: %+v", got)
	}
}
