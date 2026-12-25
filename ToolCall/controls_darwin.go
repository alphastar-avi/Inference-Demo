package main

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

func openApp(ctx context.Context, name string) (string, error) {
	if _, err := command(ctx, "/usr/bin/open", "-a", name); err != nil {
		return "", fmt.Errorf("could not open %s: %w", name, err)
	}
	return fmt.Sprintf("Opened %s.", name), nil
}

func batteryStatus(ctx context.Context) (string, error) {
	return command(ctx, "/usr/bin/pmset", "-g", "batt")
}

func outputVolume(ctx context.Context, args levelArgs) (string, error) {
	const settings = "get volume settings"
	var change string
	switch args.Action {
	case "set":
		change = fmt.Sprintf("set volume output volume %d", args.target(0))
	case "up", "down":
		current, err := command(ctx, "/usr/bin/osascript", "-e", "output volume of ("+settings+")")
		if err != nil {
			return "", err
		}
		level, err := strconv.Atoi(current)
		if err != nil || level < 0 || level > 100 {
			return "", errors.New("macOS did not report an adjustable output volume")
		}
		change = fmt.Sprintf("set volume output volume %d", args.target(level))
	case "mute":
		change = "set volume with output muted"
	case "unmute":
		change = "set volume without output muted"
	}

	script := []string{}
	if change != "" {
		script = append(script, "-e", change)
	}
	script = append(script,
		"-e", "set v to "+settings,
		"-e", `return (output volume of v as text) & "," & (output muted of v as text)`)
	reply, err := command(ctx, "/usr/bin/osascript", script...)
	if err != nil {
		return "", err
	}
	level, muted, _ := strings.Cut(reply, ",")
	n, err := strconv.Atoi(level)
	if err != nil || n < 0 || n > 100 || (muted != "true" && muted != "false") {
		return "", errors.New("macOS did not report an adjustable output volume")
	}
	if muted == "true" {
		return fmt.Sprintf("Output muted (%d%%).", n), nil
	}
	return fmt.Sprintf("Output volume is %d%%.", n), nil
}
