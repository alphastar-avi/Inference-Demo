package main

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"testing"
)

func TestSessionUnloadsOnlyModelsItLoaded(t *testing.T) {
	client := newOllama("already-loaded")
	client.session = newModelSession()
	var unloaded []string
	client.client.Transport = chatTransport(func(req *http.Request) (*http.Response, error) {
		switch req.URL.Path {
		case "/api/ps":
			return testResponse(`{"models":[{"name":"already-loaded:latest"}]}`).RoundTrip(req)
		case "/api/chat":
			var body struct {
				Model     string `json:"model"`
				KeepAlive string `json:"keep_alive"`
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			if (body.Model == "already-loaded" && body.KeepAlive != "") ||
				(body.Model == "owned:latest" && body.KeepAlive != sessionKeepAlive) {
				t.Fatalf("unexpected keep_alive for %s: %q", body.Model, body.KeepAlive)
			}
			return testResponse(`{"message":{"content":"Hi"},"done":true}`).RoundTrip(req)
		case "/api/generate":
			var body struct {
				Model     string `json:"model"`
				KeepAlive *int   `json:"keep_alive"`
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			if body.KeepAlive == nil || *body.KeepAlive != 0 {
				t.Fatal("unload must send keep_alive=0")
			}
			unloaded = append(unloaded, body.Model)
			return testResponse(`{"done":true,"done_reason":"unload"}`).RoundTrip(req)
		default:
			t.Fatalf("unexpected request to %s", req.URL.Path)
			return nil, nil
		}
	})
	for _, model := range []string{"already-loaded", "owned:latest"} {
		client.model = model
		if _, err := client.chat(context.Background(), systemPrompt, nil, tools); err != nil {
			t.Fatal(err)
		}
	}
	if err := client.session.unload(client); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(unloaded, []string{"owned:latest"}) {
		t.Fatalf("unloaded %v", unloaded)
	}
}
