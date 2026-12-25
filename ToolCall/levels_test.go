package main

import (
	"context"
	"net/http"
	"testing"
)

func TestExplicitLevelCalls(t *testing.T) {
	app := controller{ollama: newOllama("qwen3:0.6b"), dryRun: true}
	requests := 0
	app.ollama.client.Transport = chatTransport(func(req *http.Request) (*http.Response, error) {
		requests++
		switch requests {
		case 1:
			return testResponse(`{"message":{"tool_calls":[{"function":{"name":"volume","arguments":{"percent":5}}}]},"done":true}`).RoundTrip(req)
		case 2:
			return testResponse(`{"message":{"tool_calls":[{"function":{"name":"brightness","arguments":{"action":"down","percent":2}}}]},"done":true}`).RoundTrip(req)
		default:
			t.Fatal("unexpected extra request")
			return nil, nil
		}
	})
	got := app.handle(context.Background(), "increase the volume by 5% and decrease the brightness by 2%")
	if got.err != nil || len(got.actions) != 2 ||
		got.actions[0].text != `volume {"action":"up","percent":5}` ||
		got.actions[1].text != `brightness {"action":"down","percent":2}` {
		t.Fatalf("unexpected result: %+v", got)
	}
}

func TestExplicitAbsoluteLevel(t *testing.T) {
	got, err := explicitLevels("increase the volume to 60%")
	if err != nil || len(got) != 1 || got[0].args.Action != "set" || *got[0].args.Percent != 60 {
		t.Fatalf("got %+v (%v)", got, err)
	}
}
