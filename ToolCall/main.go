package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"

	tea "charm.land/bubbletea/v2"
)

func main() {
	os.Exit(run())
}

func run() int {
	model := flag.String("model", "qwen3:0.6b", "installed Ollama model with tool support")
	ask := flag.String("ask", "", "run a single request without the terminal UI")
	dryRun := flag.Bool("dry-run", false, "show the validated tool call without running it")
	flag.Parse()
	*model = strings.TrimSpace(*model)
	if flag.NArg() != 0 || *model == "" {
		flag.Usage()
		return 2
	}
	modelName := strings.ToLower(*model)
	if strings.HasSuffix(modelName, ":cloud") || strings.HasSuffix(modelName, "-cloud") {
		fmt.Fprintln(os.Stderr, "ToolCall requires a local Ollama model.")
		return 2
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	app := controller{ollama: newOllama(*model), dryRun: *dryRun}
	if *ask != "" {
		result := app.handle(ctx, *ask)
		if result.err != nil {
			fmt.Fprintln(os.Stderr, cleanText(result.err.Error()))
			return 1
		}
		fmt.Println(cleanText(result.text))
		return 0
	}

	if _, err := tea.NewProgram(newUI(ctx, app), tea.WithContext(ctx), tea.WithoutSignalHandler()).Run(); err != nil && ctx.Err() == nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}
