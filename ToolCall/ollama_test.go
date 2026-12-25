package main

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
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
		{`{"message":{"content":"Hi! What would you like to do?"}}`, nil, "Hi! What would you like to do?"},
		{`{"message":{"tool_calls":[{"function":{"name":"open_app","arguments":{"name":"Safari"}}}]}}`, []string{"open_app"}, ""},
		{`{"message":{"content":"{\"name\":\"system_status\",\"arguments\":{\"item\":\"battery\"}}"}}`, []string{"system_status"}, ""},
		{`{"message":{"content":"You can use {\"name\":\"open_app\",\"arguments\":{\"name\":\"Safari\"}}"}}`, nil, `You can use {"name":"open_app","arguments":{"name":"Safari"}}`},
		{`{"message":{"tool_calls":[{"function":{"name":"brightness","arguments":{"action":"up"}}},{"function":{"name":"open_app","arguments":{"name":"Calculator"}}}]}}`, []string{"brightness", "open_app"}, ""},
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
