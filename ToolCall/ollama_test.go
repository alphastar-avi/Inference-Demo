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
		want     string
	}{
		{`{"message":{"tool_calls":[{"function":{"name":"open_app","arguments":{"name":"Safari"}}}]}}`, "open_app"},
		{`{"message":{"content":"{\"name\":\"system_status\",\"arguments\":{\"item\":\"battery\"}}"}}`, "system_status"},
		{`{"message":{"content":"You can use {\"name\":\"open_app\",\"arguments\":{\"name\":\"Safari\"}}"}}`, ""},
		{`{"message":{"tool_calls":[{"function":{"name":"open_app","arguments":{"name":"Safari"}}},{"function":{"name":"open_app","arguments":{"name":"Calculator"}}}]}}`, ""},
	}
	for _, tt := range cases {
		o := newOllama("qwen3:0.6b")
		o.client.Transport = tt.response
		got, err := o.route(context.Background(), "example")
		if tt.want == "" && err == nil {
			t.Errorf("%s should have been rejected", tt.response)
		}
		if tt.want != "" && (got.Function.Name != tt.want || err != nil) {
			t.Errorf("%s: got %q (%v), want %q", tt.response, got.Function.Name, err, tt.want)
		}
	}
}
