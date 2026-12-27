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

const limit = 4

type row struct {
	n, attempts, failed, measured int
	first, itl, total, rate       float64
	err                           error
}

func measure(ctx context.Context, n int, send func(int) sample) row {
	r := row{n: n}
	var elapsed time.Duration
	for wave := 0; wave < 2; wave++ {
		results := make(chan sample, n)
		start := time.Now()
		for i := 0; i < n; i++ {
			id := n*(n-1) + wave*n + i + 1
			go func() { results <- send(id) }()
		}
		for i := 0; i < n; i++ {
			s := <-results
			r.attempts++
			if s.err != nil {
				r.failed++
				r.err = s.err
				continue
			}
			r.first += s.first.Seconds() * 1000
			r.total += s.total.Seconds() * 1000
			r.rate += float64(s.tokens)
			if s.tokens > 1 && s.events > 1 {
				r.itl += (s.last - s.first).Seconds() * 1000 / float64(s.tokens-1)
				r.measured++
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

func (r row) print(base row) {
	field := func(value float64, valid bool) string {
		if !valid {
			return "-"
		}
		return fmt.Sprintf("%.1f", value)
	}
	ok := r.failed < r.attempts
	bar := ""
	if base.rate > 0 && ok {
		bar = strings.Repeat("#", max(1, int(4*min(5, r.rate/base.rate)+0.5)))
	}
	fmt.Printf("%3d %4d %7s %7s %7s %6.1f%% %7s  %s\n", r.n, r.attempts, field(r.first, ok), field(r.itl, r.measured > 0), field(r.total, ok), 100*float64(r.failed)/float64(r.attempts), field(r.rate, ok), bar)
}

func run() error {
	url := flag.String("url", "", "local OpenAI-compatible endpoint")
	model := flag.String("model", "", "served model ID")
	maximum := flag.String("max", "", "maximum concurrency (1-4)")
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
	cap, err := strconv.Atoi(ask(*maximum, "Max concurrency (1-4)", "2"))
	if err != nil || cap < 1 || cap > limit {
		return errors.New("maximum must be 1 to 4")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	send := func(id int) sample { return request(ctx, target, name, id) }
	fmt.Printf("%s · %s · warming up…\n", name, target)
	if s := send(0); s.err != nil {
		return fmt.Errorf("warm-up: %w", s.err)
	}
	fmt.Println("Latency in ms · mean per request · ITL estimated")
	fmt.Println("  C  Req    TTFT     ITL   Total     Err   tok/s  throughput")
	var base, best row
	for n := 1; n <= cap; n++ {
		r := measure(ctx, n, send)
		if n == 1 {
			base = r
		}
		r.print(base)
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
