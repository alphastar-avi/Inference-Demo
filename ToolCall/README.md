# ToolCall

Control a Mac from a terminal using a local Ollama model. Type a request, see which tool ran, and get the result from macOS.

## Run it

You need macOS, Go 1.26 or newer, and [Ollama](https://ollama.com/download). Install Apple’s command-line tools with `xcode-select --install` if they’re missing. Open the Ollama app or run `ollama serve` in a separate terminal.

From the project directory, run these commands.

```sh
ollama pull qwen3:0.6b
go build -o toolcall .
./toolcall
```

Press Enter to submit, Up and Down to recall requests, and Page Up and Page Down to scroll. Use `/help` for examples or `/clear` to clear the activity. Ctrl+C cancels a pending request or quits when idle.

## What to try

| Request | Result |
| --- | --- |
| Can you open Safari? | Opens Safari with `open -a Safari` |
| Turn up the brightness | Increases the built-in display brightness by 10 percentage points |
| Turn the brightness down by 15% | Decreases brightness by 15 percentage points |
| Set the brightness to 50% | Sets the built-in display brightness to 50% |
| Set the volume to 35% | Sets the output volume to 35% |
| Mute my Mac | Mutes the output |
| How much battery is left? | Shows battery and power information from `pmset` |

You can also ask for the current brightness or volume, or for the volume to go up, down, or unmute. Name the setting in each request and send one action at a time. If the small model misses a request, try the wording in the table. Use `-model <name>` to select another installed local model with tool support.

Brightness requires an active built-in display and a build with cgo enabled. It uses macOS’s private DisplayServices framework, so support can change with macOS updates. Some audio devices expose a fixed output level and reject volume changes.

## Walk through a tool call

```sh
./toolcall -dry-run -ask 'Can you open Safari?'
```

```text
open_app {"name":"Safari"}
```

Use `./toolcall -dry-run` to inspect calls in the full terminal UI. Remove `-dry-run` to run the selected tool.

1. `ollama.go` sends a request and tool definitions to Ollama at `127.0.0.1:11434`. If the model returns a bare JSON function object, the app accepts it through the same validator as a native tool call.
2. `controls.go` validates the tool name and arguments. For an app launch, it passes the name as a single argument to `/usr/bin/open`. The model has no shell access.
3. `ui.go` displays the tool and the result returned by the Go handler. The program keeps activity and recall history in memory for the current session.

In class, try setting volume to 35% and dry-run it, then try an out-of-range value. Trace the argument through the schema and the Go validator. Then add a read-only tool such as a macOS version lookup. Register its schema in `ollama.go`, implement its handler in `controls.go`, and verify the selected tool with `-dry-run` before executing it.

```sh
go test ./...
```
