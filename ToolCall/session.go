package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
)

const sessionKeepAlive = "2m"

// A session is shared by copies of the Ollama client, including model switches.
// Models already resident before their first use are managed by their other clients.
type modelSession struct {
	mu      sync.Mutex
	active  sync.WaitGroup
	models  map[string]bool
	closing bool
}

func newModelSession() *modelSession {
	return &modelSession{models: make(map[string]bool)}
}

func modelTag(name string) string {
	name = strings.ToLower(name)
	name = strings.TrimPrefix(name, "registry.ollama.ai/")
	name = strings.TrimPrefix(name, "library/")
	last := name[strings.LastIndex(name, "/")+1:]
	if !strings.Contains(last, ":") {
		name += ":latest"
	}
	return name
}

func (s *modelSession) begin(ctx context.Context, o ollama) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closing {
		return "", context.Canceled
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	s.active.Add(1)

	name := modelTag(o.model)
	owned, checked := s.models[name]
	if !checked {
		check, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		var running struct {
			Models []struct {
				Name  string `json:"name"`
				Model string `json:"model"`
			} `json:"models"`
		}
		owned = o.requestJSON(check, http.MethodGet, "/api/ps", nil, &running) == nil
		for _, model := range running.Models {
			if name == modelTag(model.Name) || name == modelTag(model.Model) {
				owned = false
				break
			}
		}
		s.models[name] = owned
	}
	if owned {
		return sessionKeepAlive, nil
	}
	return "", nil
}

func (s *modelSession) unload(o ollama) error {
	s.mu.Lock()
	s.closing = true
	s.mu.Unlock()
	s.active.Wait()

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	var failures []error
	for name, owned := range s.models {
		if !owned {
			continue
		}
		body, err := json.Marshal(struct {
			Model     string `json:"model"`
			KeepAlive int    `json:"keep_alive"`
			Stream    bool   `json:"stream"`
		}{Model: name})
		if err != nil {
			return err
		}
		var reply struct {
			Error string `json:"error"`
		}
		err = o.requestJSON(ctx, http.MethodPost, "/api/generate", body, &reply)
		if err == nil && reply.Error != "" {
			err = errors.New(reply.Error)
		}
		if err != nil {
			failures = append(failures, fmt.Errorf("unload %s: %w", name, err))
		}
	}
	return errors.Join(failures...)
}
