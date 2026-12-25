package main

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
)

func TestDiscoverLocalToolModels(t *testing.T) {
	o := newOllama("qwen3:0.6b")
	o.client.Transport = chatTransport(func(req *http.Request) (*http.Response, error) {
		var reply testResponse
		switch req.URL.Path {
		case "/api/tags":
			reply = `{"models":[{"name":"smol:latest"},{"name":"qwen3:0.6b","size":522000000},{"name":"qwen:cloud"},{"name":"aliased-remote","remote_host":"https://example.test"},{"name":"gemma4:e2b"}]}`
		case "/api/show":
			var body struct{ Model string }
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			switch body.Model {
			case "qwen3:0.6b":
				reply = `{"capabilities":["completion","tools","thinking"]}`
			case "smol:latest":
				reply = `{"capabilities":["completion"]}`
			case "gemma4:e2b":
				reply = `{"capabilities":["tools","vision"]}`
			default:
				t.Fatalf("requested metadata for excluded model %q", body.Model)
			}
		default:
			t.Fatalf("unexpected Ollama endpoint %q", req.URL.Path)
		}
		return reply.RoundTrip(req)
	})

	got, unavailable, err := o.localToolModels(context.Background())
	if err != nil || unavailable != 0 || len(got) != 2 ||
		got[0].Name != "gemma4:e2b" || got[1].Name != "qwen3:0.6b" || !got[1].Thinking {
		t.Fatalf("got %+v, %d unavailable (%v)", got, unavailable, err)
	}
}
