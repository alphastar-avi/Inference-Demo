package main

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type testResponse string

func (r testResponse) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader(string(r))),
	}, nil
}

func TestToolResponseFormats(t *testing.T) {
	cases := []struct {
		response testResponse
		want     []string
		text     string
	}{
		{`{"message":{"content":"Hi! "}}
{"message":{"content":"What would you like to do?"},"done":true}`, nil, "Hi! What would you like to do?"},
		{`{"message":{"tool_calls":[{"function":{"name":"open_app","arguments":{"name":"Safari"}}}]},"done":true}`, []string{"open_app"}, ""},
		{`{"message":{"content":"{\"name\":\"system_status\",\"arguments\":{\"item\":\"battery\"}}"},"done":true}`, []string{"system_status"}, ""},
		{`{"message":{"content":"You can use {\"name\":\"open_app\",\"arguments\":{\"name\":\"Safari\"}}"},"done":true}`, nil, `You can use {"name":"open_app","arguments":{"name":"Safari"}}`},
		{`{"message":{"tool_calls":[{"id":"first","function":{"name":"brightness","arguments":{"action":"up"}}}]}}
{"message":{"tool_calls":[{"id":"second","function":{"name":"open_app","arguments":{"name":"Calculator"}}}]}}
{"done":true}`, []string{"brightness", "open_app"}, ""},
	}
	for _, tt := range cases {
		o := newOllama("qwen3:0.6b")
		o.client.Transport = tt.response
		got, err := o.chat(context.Background(), systemPrompt, []message{{Role: "user", Content: "example"}}, tools)
		if err != nil || got.Content != tt.text || len(got.ToolCalls) != len(tt.want) {
			t.Errorf("%s: got %+v (%v), want %v and %q", tt.response, got, err, tt.want, tt.text)
			continue
		}
		for i, name := range tt.want {
			if got.ToolCalls[i].Function.Name != name {
				t.Errorf("call %d: got %q, want %q", i, got.ToolCalls[i].Function.Name, name)
			}
		}
	}
}

func TestOllamaTiming(t *testing.T) {
	o := newOllama("qwen3:0.6b")
	o.client.Transport = testResponse(`{"message":{"thinking":"omitted from reply"}}
{"message":{"content":"Hi"}}
{"done":true,"load_duration":5000000,"eval_count":10,"eval_duration":20000000}`)
	got, err := o.chat(context.Background(), systemPrompt, nil, tools)
	if err != nil || got.Content != "Hi" {
		t.Fatalf("response: %+v (%v)", got, err)
	}
	s := got.stats
	if s.firstOutput < 0 || s.firstReply < s.firstOutput || s.elapsed < s.firstReply ||
		s.load != 5*time.Millisecond || s.meanTokenTime() != 2*time.Millisecond {
		t.Fatalf("incorrect metrics: %+v", s)
	}
}

func TestZeroDurationIsAMeasurement(t *testing.T) {
	if got := formatTiming(0); got != "0.0 ms" {
		t.Fatalf("zero-duration sample displayed as %q", got)
	}
	if got := formatTiming((generationStats{}).meanTokenTime()); got != "—" {
		t.Fatalf("missing decode sample displayed as %q", got)
	}
}

func TestRejectIncompleteStream(t *testing.T) {
	o := newOllama("qwen3:0.6b")
	o.client.Transport = testResponse(`{"message":{"tool_calls":[{"id":"first","function":{"name":"open_app","arguments":{"name":"Safari"}}}]}}`)
	if got, err := o.chat(context.Background(), systemPrompt, nil, tools); err == nil || len(got.ToolCalls) > 0 {
		t.Fatalf("accepted tool call from a stream without a final frame: %+v (%v)", got, err)
	}
}
