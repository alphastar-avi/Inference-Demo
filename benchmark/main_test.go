package main

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestLocalOnly(t *testing.T) {
	for _, raw := range []string{"https://example.com", "127.0.0.1@evil.com", "http://localhost/api/chat", "192.168.1.2:8000", "http://localhost:8000/?next=x"} {
		if _, err := endpoint(raw); err == nil {
			t.Errorf("accepted %q", raw)
		}
	}
	for _, raw := range []string{"localhost:8000", "http://127.0.0.1:8000/v1/", "localhost:8000/v1/chat/completions"} {
		if got, err := endpoint(raw); err != nil || got != "http://127.0.0.1:8000/v1/chat/completions" {
			t.Errorf("%s: %s %v", raw, got, err)
		}
	}
}

func TestStream(t *testing.T) {
	const output = `data: {"choices":[{"delta":{"role":"assistant","content":""}}]}

data: {"choices":[{"delta":{"reasoning":"x"}}]}
data: {"choices":[{"delta":{"content":"y"},"finish_reason":"length"}]}
`
	const usage = "data: {\"choices\":[],\"usage\":{\"completion_tokens\":3}}\n"
	const done = "data: [DONE]\n"
	s := readStream(strings.NewReader(output+usage+done), time.Now())
	if s.err != nil || s.events != 2 || s.tokens != 3 {
		t.Fatal(s)
	}
	for _, bad := range []string{output + usage, usage + done, output + done, "data: bad\n" + output + usage + done, "data: {\"error\":{}}\n" + output + usage + done} {
		if readStream(strings.NewReader(bad), time.Now()).err == nil {
			t.Error("accepted invalid stream", bad)
		}
	}
}

func TestWaves(t *testing.T) {
	good := sample{tokens: 3, events: 2, first: time.Millisecond, last: 9 * time.Millisecond, total: 10 * time.Millisecond}
	r := measure(context.Background(), 2, func(int) sample { return good })
	if r.attempts != 4 || r.itl != 4 || r.first != 1 || r.total != 10 || !r.eligible(r) {
		t.Fatal(r)
	}
	partial := measure(context.Background(), 2, func(id int) sample {
		if id%2 == 0 {
			return sample{err: errors.New("timeout")}
		}
		return good
	})
	if partial.attempts != 2 || partial.failed != 1 || partial.itl != 4 || partial.eligible(r) {
		t.Fatal(partial)
	}
	slow := r
	slow.first = 251
	if slow.eligible(r) {
		t.Fatal("accepted high TTFT")
	}
}

func TestOutputOverlap(t *testing.T) {
	for _, test := range []struct {
		name string
		gap  time.Duration
		want int
	}{
		{"overlapping", time.Millisecond, 2},
		{"queued", 20 * time.Millisecond, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			start := time.Now()
			r := measure(context.Background(), 2, func(id int) sample {
				return sample{
					start:  start.Add(time.Duration(id%2) * test.gap),
					tokens: 3, events: 2,
					first: time.Millisecond, last: 10 * time.Millisecond,
				}
			})
			if r.comparable != 2 || r.overlap != test.want {
				t.Fatalf("got %d/%d, want %d/2", r.overlap, r.comparable, test.want)
			}
		})
	}
}
