package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

func endpoint(raw string) (string, error) {
	if !strings.Contains(raw, "://") {
		raw = "http://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "http" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("use a local HTTP URL without credentials or query parameters")
	}
	switch u.Hostname() {
	case "localhost":
		port := u.Port()
		u.Host = "127.0.0.1"
		if port != "" {
			u.Host += ":" + port
		}
	case "127.0.0.1", "::1":
	default:
		return "", errors.New("only localhost, 127.0.0.1 or [::1] allowed")
	}
	switch strings.TrimRight(u.Path, "/") {
	case "", "/v1", "/v1/chat/completions":
		return "http://" + u.Host + "/v1/chat/completions", nil
	}
	return "", errors.New("expected /v1/chat/completions")
}

var client = &http.Client{
	Timeout:       30 * time.Second,
	Transport:     &http.Transport{MaxIdleConnsPerHost: limit},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

type sample struct {
	start              time.Time
	first, last, total time.Duration
	tokens, events     int
	err                error
}

func request(ctx context.Context, target, model string, id int) sample {
	prompt := fmt.Sprintf("Test %02d. Count from 1 to 100, separated by spaces.", id)
	body, _ := json.Marshal(map[string]any{
		"model": model, "messages": []map[string]string{{"role": "user", "content": prompt}},
		"temperature": 0, "max_tokens": 24, "stream": true, "stream_options": map[string]bool{"include_usage": true},
	})
	req, err := http.NewRequestWithContext(ctx, "POST", target, bytes.NewReader(body))
	if err != nil {
		return sample{err: err}
	}
	req.Header.Set("Content-Type", "application/json")
	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		return sample{err: err}
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return sample{err: fmt.Errorf("HTTP %s (check model and endpoint)", resp.Status)}
	}
	return readStream(io.LimitReader(resp.Body, 1<<20), start)
}

type chunk struct {
	Error json.RawMessage
	Usage struct {
		Tokens int `json:"completion_tokens"`
	}
	Choices []struct {
		Delta struct {
			Content, Reasoning string
			ReasoningContent   string `json:"reasoning_content"`
		}
		Finish string `json:"finish_reason"`
	}
}

func readStream(r io.Reader, start time.Time) sample {
	s := sample{start: start}
	scan := bufio.NewScanner(r)
	finished := false
	for scan.Scan() {
		line, ok := strings.CutPrefix(scan.Text(), "data:")
		if !ok {
			continue
		}
		data := strings.TrimSpace(line)
		if data == "[DONE]" {
			if !finished || s.events == 0 || s.tokens < 1 {
				return sample{err: errors.New("missing output, finish reason or token usage")}
			}
			s.total = time.Since(start)
			return s
		}
		var c chunk
		if json.Unmarshal([]byte(data), &c) != nil || (c.Error != nil && string(c.Error) != "null") {
			return sample{err: errors.New("invalid event or server error")}
		}
		if c.Usage.Tokens > 0 {
			s.tokens = c.Usage.Tokens
		}
		for _, choice := range c.Choices {
			switch choice.Finish {
			case "stop", "length":
				finished = true
			case "":
			default:
				return sample{err: errors.New("unexpected finish reason")}
			}
			d := choice.Delta
			if d.Content != "" || d.Reasoning != "" || d.ReasoningContent != "" {
				s.last = time.Since(start)
				if s.events == 0 {
					s.first = s.last
				}
				s.events++
			}
		}
	}
	if err := scan.Err(); err != nil {
		return sample{err: err}
	}
	return sample{err: errors.New("stream ended before [DONE]")}
}
