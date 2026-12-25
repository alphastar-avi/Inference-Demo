# ToolCall

Chat with a local Ollama model and control your Mac from the same terminal. Ask a question or ask it to do something. When the model chooses a tool, ToolCall shows the result from macOS.

## Run it

You need macOS, Go 1.26 or newer, and [Ollama](https://ollama.com/download). Install Apple’s command-line tools with `xcode-select --install` if they’re missing. Open the Ollama app or run `ollama serve` in a separate terminal.

From the project directory, run these commands.

```sh
ollama pull qwen3:0.6b
go build -o toolcall .
./toolcall
```

Press Enter to send, Up and Down to recall messages, and Page Up and Page Down to scroll. Use `/help` for examples or `/clear` to start a new conversation. Ctrl+C cancels a pending request or quits when idle.

## What to try

| Request | Result |
| --- | --- |
| Hi | A reply from the local model |
| What can you do? | The model describes the available tools |
| Can you open Safari? | Opens Safari with `open -a Safari` |
| Turn up the brightness and open Calculator | Raises the brightness and opens Calculator in order |
| Turn up the brightness | Increases the built-in display brightness by 10 percentage points |
| Turn the brightness down by 15% | Decreases brightness by 15 percentage points |
| Set the brightness to 50% | Sets the built-in display brightness to 50% |
| Set the volume to 35% | Sets the output volume to 35% |
| Mute my Mac | Mutes the output |
| How much battery is left? | Shows battery and power information from `pmset` |

The model receives the last eight turns, including tool results, so you can ask follow-up questions. ToolCall accepts up to four tool calls per message. Clear the conversation with `/clear`. If the small model misses a request, try the wording in the table or use `-model <name>` to select another installed local model with tool support.

Brightness requires an active built-in display and a build with cgo enabled. It uses macOS’s private DisplayServices framework, so support can change with macOS updates. Some audio devices expose a fixed output level and reject volume changes.

## Walk through a tool call

```sh
./toolcall -dry-run -ask 'Can you open Safari?'
```

```text
open_app {"name":"Safari"}
```

Use `./toolcall -dry-run` to inspect calls in the full terminal UI. Chat still uses the model in this mode. Remove `-dry-run` to run the selected tools.

1. `ollama.go` sends the conversation and available tool definitions to Ollama at `127.0.0.1:11434`. Replies can contain text or tool calls. [Ollama tool calling](https://docs.ollama.com/capabilities/tool-calling)
2. `chat.go` handles the reply. It displays conversational text or runs the selected tools in order and records their results for the next turn.
3. `controls.go` validates each tool name and its arguments. For an app launch, it passes the name as a single argument to `/usr/bin/open`. The model has no shell access.
4. `ui.go` displays messages and tool results. The app keeps the conversation and input recall in memory for the current session.

Run `ollama ps` in another terminal after sending a message to see the loaded model.

In class, try setting volume to 35% and dry-run it, then try an out-of-range value. Trace the argument through the schema and the Go validator. Then add a read-only tool such as a macOS version lookup. Register its schema in `ollama.go`, implement its handler in `controls.go`, and verify the selected tool with `-dry-run` before executing it.

```sh
go test ./...
```
