package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

	tea "charm.land/bubbletea/v2"
)

func main() {
	os.Exit(run())
}

func run() int {
	model := flag.String("model", "qwen3:0.6b", "installed Ollama model with tool support")
	ask := flag.String("ask", "", "run a single request without the terminal UI")
	dryRun := flag.Bool("dry-run", false, "show validated tool calls without running them")
	think := flag.Bool("think", false, "enable thinking on models that support it")
	metrics := flag.Bool("metrics", false, "print model timing to stderr with -ask")
	flag.Parse()
	*model = strings.TrimSpace(*model)
	if flag.NArg() != 0 || *model == "" {
		flag.Usage()
		return 2
	}
	if isCloudModel(*model) {
		fmt.Fprintln(os.Stderr, "ToolCall requires a local Ollama model.")
		return 2
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	app := controller{ollama: newOllama(*model), dryRun: *dryRun}
	app.ollama.session = newModelSession()
	defer func() {
		stop()
		if err := app.ollama.session.unload(app.ollama); err != nil {
			fmt.Fprintln(os.Stderr, cleanText(err.Error()))
		}
	}()
	app.ollama.think = *think
	if *ask != "" {
		turn := app.handle(ctx, *ask)
		exitCode := 0
		for _, action := range turn.actions {
			if action.err != nil {
				fmt.Fprintln(os.Stderr, cleanText(action.err.Error()))
				exitCode = 1
			} else {
				fmt.Println(cleanText(action.text))
			}
		}
		if turn.reply != "" {
			fmt.Println(cleanText(turn.reply))
		}
		if turn.err != nil {
			fmt.Fprintln(os.Stderr, cleanText(turn.err.Error()))
			exitCode = 1
		}
		if *metrics {
			for i, stat := range turn.generations {
				fmt.Fprintf(os.Stderr, "Ollama %d  TTFT %s  reply %s  decode/token %s  %d generated  %d/%d prompt/context  %d/%d prior turns  load %s  total %s\n",
					i+1, formatTiming(stat.firstOutput), formatTiming(stat.firstReply),
					formatTiming(stat.meanTokenTime()), stat.tokens, stat.promptTokens, contextWindow, stat.priorTurns, contextTurns,
					formatTiming(stat.load), formatTiming(stat.elapsed))
			}
			if len(turn.generations) == 0 && turn.err == nil {
				fmt.Fprintln(os.Stderr, "Local reply. No Ollama request.")
			}
		}
		return exitCode
	}

	if _, err := tea.NewProgram(newUI(ctx, app), tea.WithContext(ctx), tea.WithoutSignalHandler()).Run(); err != nil && ctx.Err() == nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}
