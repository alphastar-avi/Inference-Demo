# Hands-On 3 · ToolCall

ToolCall is a Go terminal app for local Ollama inference and a small set of desktop controls. Use it to see the path from a prompt to a validated tool call, an operating system action, and a result. [Architecture and contributor guide](architecture.md)

## Setup

For a prebuilt binary, see the [latest ToolCall release](https://github.com/alphastar-avi/Inference-Demo/releases/latest). To build from this folder, install Go 1.26 or newer and [Ollama](https://ollama.com/download). Start the Ollama app, or run `ollama serve` in a separate terminal.

### macOS

Install the Apple command-line tools with `xcode-select --install` if required. Brightness uses cgo to call macOS display APIs.

```sh
ollama pull qwen3:0.6b
go build -o toolcall .
./toolcall
```

### Windows 10 or 11

Use Windows Terminal or another terminal with interactive console support. The Windows handlers use the built-in Windows PowerShell, Core Audio, WMI, and the Windows shell. The Windows build needs no C compiler.

```powershell
ollama pull qwen3:0.6b
go build -o toolcall.exe .
.\toolcall.exe
```

ToolCall shows **macOS** or **Windows** next to its name in the terminal header. Its tool examples use apps for the detected platform.

## Try it

| Message | What it does |
| --- | --- |
| What can you do? | Asks the model for a text reply |
| Can you open Safari? | Requests Safari on macOS |
| Can you open Notepad? | Requests Notepad on Windows |
| Increase volume by 5% and decrease brightness by 2% | Requests two relative adjustments in order |
| Set my volume to 35% | Requests an absolute level |
| How much battery is left? | Reads system power information |

Use `/model` to select an installed tool-capable model. `/trace` toggles the panel, `/trace-thinking` toggles model thinking, and `/clear` resets the conversation. Use Up and Down to recall prompts, Page Up and Page Down to scroll, and Ctrl+C to cancel a pending request or quit when idle.

Use dry-run mode to see validated calls before changing settings.

```sh
./toolcall -dry-run -metrics -ask 'Increase volume by 5% and decrease brightness by 2%'
```

On Windows use `.\toolcall.exe` with the same flags.

### How a tool call works

1. **Go sends HTTP JSON to Ollama.** Your current model is Qwen3. ToolCall posts to `127.0.0.1:11434/api/chat` with your message, recent history, and a `system` message that describes how to behave. A separate `tools` array lists each available function and its argument schema.
2. **Ollama streams JSON back.** An ordinary answer arrives as `message.content`. A tool request arrives in `message.tool_calls`.

   ```json
   {"function":{"name":"volume","arguments":{"action":"up","percent":5}}}
   ```

3. **Go validates and dispatches the call.** The JSON arrives over HTTP. Go decodes it into a struct, checks the tool name and arguments, then calls the registered handler. For volume, that handler uses macOS’s `osascript`. ToolCall displays the result and saves it for the next turn. [Ollama tool calling](https://docs.ollama.com/capabilities/tool-calling)

The **Go dispatcher is the execution boundary**. The system prompt guides the model, and the schema describes what it can request. For a general question like “What is OpenAI?”, ToolCall asks for a text reply with the tools omitted. The small model can still get facts wrong.

The volume example uses the default model and the macOS handler. The Windows handler uses Core Audio. Both use the same tool name and argument schema.

## Platform support

| Tool | macOS | Windows |
| --- | --- | --- |
| Open app | Launches or activates an installed app by name with `open -a` | Resolves the Start menu display name to an AppID and requests launch through Explorer |
| Brightness | Built-in panel through DisplayServices | Active display with WMI brightness support, usually a laptop panel |
| Volume and mute | macOS output controls through `osascript` | Default multimedia output endpoint through Core Audio |
| Battery | `pmset -g batt` | Win32 `GetSystemPowerStatus` |

Windows launches apps listed in the current user's Start menu. Screen brightness depends on the monitor and driver. A desktop or external monitor can lack brightness control, and some audio outputs expose a fixed volume. The Windows build and hosted checks do not replace a physical laptop test for screen or audio behavior.

## What the stream shows

Ollama sends several newline-delimited JSON objects over one HTTP response. A chunk can contain part of a chat reply, a tool call, or timing data. ToolCall reads the stream through the final `done` chunk before displaying the completed result or running a tool. Trace measures the first output chunk and uses Ollama's generation duration and token count to show mean decode time per token. One chunk can contain several tokens. [Ollama streaming](https://docs.ollama.com/capabilities/streaming)

ToolCall keeps the **eight previous conversation turns** in memory. Each turn groups a user message with its assistant reply and any tool results. It sends those turns plus the new message and requests a **4,096-token** window. Ollama can trim older messages to fit. Trace separately shows saved turns, prior turns sent, and actual prompt tokens. A targeted retry can send zero prior turns. [Ollama context length](https://docs.ollama.com/context-length)

## Quitting and model memory

Ctrl+C cancels a pending request. Press it again when idle, or use `/quit`, to exit. On a normal exit ToolCall asks Ollama to unload the models it found absent before its first use. It leaves the shared Ollama server and preloaded models available. A model ToolCall loads has a two-minute idle expiry if the client is stopped abruptly. Ollama shares weights across clients, so another client can start using the same model during the session. Use `ollama ps` to check model residency. [Ollama model unloading](https://docs.ollama.com/faq#how-do-i-keep-a-model-loaded-in-memory-or-make-it-unload-immediately)

From `ToolCall/`, run `go test ./...` and `go vet ./...` before committing. See [architecture.md](architecture.md) for the request lifecycle, Windows implementation, and how to add a tool.


## Check this laptop

Start here when checking compatibility for yourself or for someone using a coding agent.

1. Identify the OS and architecture. The supported desktop targets are macOS and Windows 10 or 11 on x64 or ARM64. Check `go version`, `go env GOOS GOARCH CGO_ENABLED` and `ollama list` when building from source.
2. From this folder, run `go test ./...`, `go vet ./...` and the platform build above. These checks work without Ollama running.
3. Start Ollama and run a dry run, such as `./toolcall -dry-run -ask 'Open Safari'` on macOS or `.\toolcall.exe -dry-run -ask 'Open Notepad'` on Windows. Check the returned tool name and arguments. Then run a read-only prompt such as `What is the current volume?` and report what the OS returns.
4. For a live desktop test, ask before opening apps or changing settings on someone else's machine. Test an installed app, the active audio endpoint, and the built-in display separately. Record which operations actually worked and restore changed settings. A dry run checks routing. A build or CI result alone cannot verify a specific laptop's hardware.
