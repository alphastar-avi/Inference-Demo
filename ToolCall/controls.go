package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const maxRequest = 500

var absoluteLevel = regexp.MustCompile(`\b(brightness|volume) to ([0-9]+)\s*%?[.?!]?$`)

type controller struct {
	ollama ollama
	dryRun bool
}

type result struct {
	tool string
	text string
	err  error
}

func (c controller) handle(ctx context.Context, input string) result {
	input = strings.TrimSpace(input)
	if input == "" || utf8.RuneCountInString(input) > maxRequest {
		return result{err: fmt.Errorf("enter a request of 1 to %d characters", maxRequest)}
	}
	normalized := strings.ToLower(strings.Join(strings.Fields(input), " "))
	for _, prefix := range []string{"how can i ", "how do i ", "how to ", "explain how ", "do not ", "don't "} {
		if strings.HasPrefix(normalized, prefix) {
			return result{err: errors.New("ask for a direct action, such as “Open Safari” or “Turn up the volume”")}
		}
	}
	call, err := c.ollama.route(ctx, input)
	if err != nil {
		return result{err: err}
	}
	if err := checkAbsoluteLevel(normalized, &call); err != nil {
		return result{err: err}
	}
	return execute(ctx, call, c.dryRun)
}

// For an explicit "volume to 35%" request, the model sometimes supplies the
// correct tool and percent but omits "set". Fill it in only when both agree.
func checkAbsoluteLevel(request string, call *toolCall) error {
	match := absoluteLevel.FindStringSubmatch(request)
	if match == nil {
		return nil
	}
	level, err := strconv.Atoi(match[2])
	if err != nil || level > 100 {
		return errors.New("percentage must be from 0 to 100")
	}
	var args levelArgs
	if call.Function.Name != match[1] || decodeArgs(call.Function.Arguments, &args) != nil ||
		args.Percent == nil || *args.Percent != level || (args.Action != "" && args.Action != "set") {
		return errors.New("the selected tool did not match the requested setting and percentage")
	}
	if args.Action == "" {
		args.Action = "set"
		call.Function.Arguments, err = json.Marshal(args)
	}
	return err
}

type levelArgs struct {
	Action  string `json:"action"`
	Percent *int   `json:"percent,omitempty"`
}

func (a levelArgs) validate() error {
	switch a.Action {
	case "set":
		if a.Percent == nil {
			return errors.New("set requires a percentage")
		}
	case "up", "down":
		// The default step is applied during execution.
	case "get":
		if a.Percent != nil {
			return fmt.Errorf("%q does not take a percentage", a.Action)
		}
	default:
		return fmt.Errorf("unsupported action %q", a.Action)
	}
	if a.Percent != nil && (*a.Percent < 0 || *a.Percent > 100) {
		return errors.New("percentage must be from 0 to 100")
	}
	return nil
}

func (a levelArgs) target(current int) int {
	if a.Action == "set" {
		return *a.Percent
	}
	step := 10
	if a.Percent != nil {
		step = *a.Percent
	}
	if a.Action == "down" {
		step = -step
	}
	return min(100, max(0, current+step))
}

func execute(ctx context.Context, call toolCall, dryRun bool) result {
	name, raw := call.Function.Name, call.Function.Arguments
	run := func(arguments any, action func(context.Context) (string, error)) result {
		if dryRun {
			encoded, err := json.Marshal(arguments)
			return result{tool: name, text: name + " " + string(encoded), err: err}
		}
		if runtime.GOOS != "darwin" {
			return result{tool: name, err: errors.New("system controls require macOS")}
		}
		ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
		defer cancel()
		if err := ctx.Err(); err != nil {
			return result{tool: name, err: err}
		}
		text, err := action(ctx)
		return result{tool: name, text: text, err: err}
	}
	reject := func(err error) result {
		return result{err: fmt.Errorf("rejected tool call %q: %w", name, err)}
	}

	switch name {
	case "open_app":
		var args struct {
			Name string `json:"name"`
		}
		if err := decodeArgs(raw, &args); err != nil {
			return reject(err)
		}
		args.Name = strings.TrimSpace(args.Name)
		first, _ := utf8.DecodeRuneInString(args.Name)
		if !unicode.IsLetter(first) && !unicode.IsNumber(first) || utf8.RuneCountInString(args.Name) > 120 ||
			strings.ContainsAny(args.Name, "/\\:") || strings.ContainsFunc(args.Name, unicode.IsControl) {
			return reject(errors.New("expected an app name such as Safari or Google Chrome"))
		}
		return run(args, func(ctx context.Context) (string, error) {
			_, err := command(ctx, "/usr/bin/open", "-a", args.Name)
			if err != nil {
				return "", fmt.Errorf("could not open %s: %w", args.Name, err)
			}
			return fmt.Sprintf("Opened %s.", args.Name), nil
		})
	case "brightness", "volume":
		var args levelArgs
		if err := decodeArgs(raw, &args); err != nil {
			return reject(err)
		}
		if err := args.validate(); err != nil {
			return reject(err)
		}
		if name == "brightness" {
			return run(args, func(ctx context.Context) (string, error) {
				return displayBrightness(ctx, args)
			})
		}
		return run(args, func(ctx context.Context) (string, error) {
			return outputVolume(ctx, args)
		})
	case "set_mute":
		var args struct {
			Muted *bool `json:"muted"`
		}
		if err := decodeArgs(raw, &args); err != nil {
			return reject(err)
		}
		if args.Muted == nil {
			return reject(errors.New("muted must be true or false"))
		}
		return run(args, func(ctx context.Context) (string, error) {
			action := "unmute"
			if *args.Muted {
				action = "mute"
			}
			return outputVolume(ctx, levelArgs{Action: action})
		})
	case "system_status":
		var args struct {
			Item string `json:"item"`
		}
		if err := decodeArgs(raw, &args); err != nil {
			return reject(err)
		}
		read := levelArgs{Action: "get"}
		switch args.Item {
		case "battery":
			return run(args, func(ctx context.Context) (string, error) {
				return command(ctx, "/usr/bin/pmset", "-g", "batt")
			})
		case "brightness":
			return run(args, func(ctx context.Context) (string, error) {
				return displayBrightness(ctx, read)
			})
		case "volume":
			return run(args, func(ctx context.Context) (string, error) {
				return outputVolume(ctx, read)
			})
		default:
			return reject(fmt.Errorf("unsupported status item %q", args.Item))
		}
	default:
		return reject(errors.New("tool is not available"))
	}
}

func decodeArgs(raw json.RawMessage, dst any) error {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || raw[0] != '{' {
		return errors.New("arguments must be a JSON object")
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		return err
	}
	if decoder.Decode(new(any)) != io.EOF {
		return errors.New("expected one JSON object")
	}
	return nil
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

func command(ctx context.Context, path string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, path, args...)
	output, err := cmd.CombinedOutput()
	detail := strings.TrimSpace(string(output))
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if err != nil && detail != "" {
		return "", errors.New(detail)
	}
	return detail, err
}

// cleanText removes terminal control characters from error messages and tool output.
func cleanText(text string) string {
	return strings.Map(func(r rune) rune {
		if r == '\t' {
			return ' '
		}
		if unicode.IsControl(r) && r != '\n' {
			return -1
		}
		return r
	}, text)
}
