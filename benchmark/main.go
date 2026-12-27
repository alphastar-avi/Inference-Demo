package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"time"
)

const (
	limit  = 8
	bursts = 2
)

type row struct {
	n, attempts, failed, measured int
	first, itl, total, rate       float64
	err                           error
	overlap, comparable           int
}

func measure(ctx context.Context, n int, send func(int) sample) row {
	r := row{n: n}
	var elapsed time.Duration
	for wave := 0; wave < bursts; wave++ {
		results := make(chan sample, n)
		start := time.Now()
		for i := 0; i < n; i++ {
			id := n*(n-1) + wave*n + i + 1
			go func() { results <- send(id) }()
		}
		var first, last time.Time
		outputIntervals := 0
		for i := 0; i < n; i++ {
			s := <-results
			r.attempts++
			if s.err != nil {
				r.failed++
				r.err = s.err
				continue
			}
			if s.events > 1 && !s.start.IsZero() {
				outputIntervals++
				begin, end := s.start.Add(s.first), s.start.Add(s.last)
				if begin.After(first) {
					first = begin
				}
				if last.IsZero() || end.Before(last) {
					last = end
				}
			}
			r.first += s.first.Seconds() * 1000
			r.total += s.total.Seconds() * 1000
			r.rate += float64(s.tokens)
			if s.tokens > 1 && s.events > 1 {
				r.itl += (s.last - s.first).Seconds() * 1000 / float64(s.tokens-1)
				r.measured++
			}
		}
		if n > 1 && outputIntervals == n {
			r.comparable++
			if first.Before(last) {
				r.overlap++
			}
		}
		elapsed += time.Since(start)
		if r.failed > 0 || ctx.Err() != nil {
			break
		}
	}
	if ok := r.attempts - r.failed; ok > 0 {
		r.first /= float64(ok)
		r.total /= float64(ok)
		r.rate /= elapsed.Seconds()
	}
	if r.measured > 0 {
		r.itl /= float64(r.measured)
	}
	return r
}

func (r row) eligible(base row) bool {
	return r.failed == 0 && r.measured == r.attempts && r.first <= max(250, 2*base.first) && r.itl <= 2*base.itl
}

func (r row) print() {
	field := func(value float64, valid bool) string {
		if !valid {
			return "—"
		}
		return fmt.Sprintf("%.1f", value)
	}
	ok := r.failed < r.attempts
	overlap := "—"
	if r.comparable > 0 {
		overlap = fmt.Sprintf("%d/%d", r.overlap, r.comparable)
	}
	fmt.Printf(" %2d %9d %10s %10s %10s %8.1f%% %10s %9s\n",
		r.n, r.attempts, field(r.first, ok), field(r.itl, r.measured > 0),
		field(r.total, ok), 100*float64(r.failed)/float64(r.attempts), field(r.rate, ok), overlap)
}

func printThroughput(rows []row) {
	var peak float64
	for _, r := range rows {
		peak = max(peak, r.rate)
	}
	if peak <= 0 {
		return
	}
	fmt.Println("\nThroughput · output tokens/sec")
	for _, r := range rows {
		if r.failed == r.attempts {
			continue
		}
		bar := strings.Repeat("█", max(1, int(32*r.rate/peak+0.5)))
		fmt.Printf(" %2d  %-32s  %6.1f\n", r.n, bar, r.rate)
	}
}

func run() error {
	url := flag.String("url", "", "local OpenAI-compatible endpoint")
	model := flag.String("model", "", "served model ID")
	maxLabel := fmt.Sprintf("Max concurrency (1-%d)", limit)
	maximum := flag.String("max", "", maxLabel)
	flag.Parse()
	in := bufio.NewScanner(os.Stdin)
	ask := func(value, label, def string) string {
		if value != "" {
			return strings.TrimSpace(value)
		}
		fmt.Printf("%s [%s]: ", label, def)
		if !in.Scan() {
			return ""
		}
		if v := strings.TrimSpace(in.Text()); v != "" {
			return v
		}
		return def
	}
	target, err := endpoint(ask(*url, "Endpoint", "http://127.0.0.1:11434"))
	if err != nil {
		return err
	}
	def := "qwen3:0.6b"
	if strings.Contains(target, ":8000/") {
		def = "Qwen/Qwen3-0.6B"
	}
	name := ask(*model, "Model", def)
	if name == "" || strings.Contains(strings.ToLower(name), ":cloud") || strings.HasSuffix(strings.ToLower(name), "-cloud") {
		return errors.New("enter a local model ID")
	}
	cap, err := strconv.Atoi(ask(*maximum, maxLabel, "2"))
	if err != nil || cap < 1 || cap > limit {
		return fmt.Errorf("maximum must be 1 to %d", limit)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	send := func(id int) sample { return request(ctx, target, name, id) }
	fmt.Printf("%s · %s · warming up…\n", name, target)
	if s := send(0); s.err != nil {
		return fmt.Errorf("warm-up: %w\nCheck that Ollama or vLLM is running at %s and serves %s", s.err, target, name)
	}
	fmt.Println("\nResults · mean latency · ITL estimated")
	fmt.Printf(" %2s %9s %10s %10s %10s %9s %10s %9s\n", "C", "Requests", "TTFT ms", "ITL ms", "Total ms", "Errors", "tok/s", "Overlap")
	fmt.Println(strings.Repeat("─", 77))
	var rows []row
	var base, best row
	for n := 1; n <= cap; n++ {
		r := measure(ctx, n, send)
		if n == 1 {
			base = r
		}
		r.print()
		rows = append(rows, r)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if r.eligible(base) && (best.n == 0 || r.rate > best.rate*1.05) {
			best = r
		}
		if r.err != nil {
			err = r.err
			break
		}
	}
	printThroughput(rows)
	fmt.Println("\nOverlap counts bursts where every response streamed output at the same time.")
	if best.n == 0 {
		fmt.Println("No recommendation. Need complete streams with measurable ITL.")
	} else {
		fmt.Printf("Suggested concurrency: %d for this short workload.\n", best.n)
	}
	return err
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
