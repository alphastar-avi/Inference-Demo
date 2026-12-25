# ToolCall architecture

ToolCall is an Ollama client and a desktop tool runner. The model chooses from schemas supplied by the client. Go owns the conversation, validates each request for an action, selects the platform handler, and records the result.

## Repository map

| Path | Responsibility |
| --- | --- |
| [ToolCall/main.go](main.go) | Flags, signal context, terminal or one-shot entry point, and shutdown |
| [ToolCall/ui.go](ui.go), [trace.go](trace.go), [picker.go](picker.go) | Bubble Tea input, slash commands, timings, call log, and model picker |
| [ToolCall/chat.go](chat.go), [levels.go](levels.go) | Conversation state, chat versus action routing, focused retries, and explicit percentage checks |
| [ToolCall/ollama.go](ollama.go) | Tool schemas, request encoding, streamed response collection, and generation statistics |
| [ToolCall/models.go](models.go), [session.go](session.go) | Local model discovery and model lifetime |
| [ToolCall/controls.go](controls.go) | Go argument decoding, validation, dry-run output, and tool dispatch |
| [ToolCall/controls_darwin.go](controls_darwin.go), [brightness_darwin.go](brightness_darwin.go) | macOS handlers |
| [ToolCall/controls_windows.go](controls_windows.go), [windows/](windows/) | Windows handlers and embedded PowerShell scripts |

The repository root is the Git root. The Go module root is `ToolCall/`. Build and test from that directory. The terminal header reports the platform from `runtime.GOOS`. Go selects the backend by filename suffix and build constraints. Other platforms can chat and inspect dry-run calls.

## One request, end to end

```mermaid
flowchart LR
    Input["Terminal input"] --> Controller["Go controller"]
    Controller -->|"HTTP JSON with messages and tools"| Ollama["Local Ollama model"]
    Ollama -->|"NDJSON stream"| Decode["Go decoder"]
    Decode -->|"Reply text"| UI["Chat and Trace"]
    Decode -->|"Tool proposal"| Validate["Validate name and arguments"]
    Validate -->|"Valid live call"| OS["macOS or Windows handler"]
    Validate -->|"Dry run"| UI
    OS --> UI
    OS -->|"Tool result for a future request"| Controller
```

1. Bubble Tea reads input and runs a command with a cancellable context. The controller handles slash commands locally, sends clearly informational requests with the tool array omitted, and offers the registered tools for possible system actions.
2. The Go HTTP client posts to `http://127.0.0.1:11434/api/chat`. The system message describes the behavior. The separate `tools` array advertises function names, descriptions, required fields, and argument types. Ollama renders the model's chat template and runs inference.
3. Ollama streams JSON objects over the HTTP response. The client joins text chunks, collects tool proposals in order, and waits for the terminal `done` frame. A stream that closes early or ends at the output limit with an incomplete tool sequence stops dispatch.
4. Go checks the proposed tool against the registered dispatch cases, decodes arguments into Go structs, and rejects unknown fields and out-of-range levels. For completely explicit volume or brightness requests it checks `by` as a relative step and `to` as an absolute target. It can fill an omitted argument from those words when the returned tool and other supplied values agree. It asks the model again for a missing or conflicting call in a fully specified group before executing that group.
5. The selected handler receives typed data. A macOS launch passes the name as a separate argument to `/usr/bin/open`. The Windows launch matches the name against Start menu registrations. Plain model text is displayed as chat. It has no execution path. In dry run the same validation returns JSON arguments without invoking the handler.
6. A live tool result is displayed immediately and recorded as a `tool` message for a future turn. Calls in a group run in order. A successful earlier operating system action remains applied if a later handler fails.

For example, the model can propose `{"function":{"name":"volume","arguments":{"action":"up","percent":5}}}`. The model's output is data over HTTP. The Go handler uses typed arguments and chooses the native mechanism. Execution does not depend on a framework or on interpreting text as shell code. [Ollama Chat API](https://docs.ollama.com/api/chat) · [Ollama tool calling](https://docs.ollama.com/capabilities/tool-calling)

## Streams, history and Trace

A stream is one response delivered incrementally, as newline-delimited JSON. There is no second HTTP call for each token. A chunk can hold an answer fragment, a thinking fragment, a full tool call, or the final counts. This client buffers the visible answer until completion. TTFT records when the first output appears on the wire, and first reply timing excludes thinking chunks. Decode per token is `eval_duration / eval_count`, a mean from Ollama's final frame. The tool timestamp is recorded separately when dispatch is attempted. [Ollama streaming](https://docs.ollama.com/capabilities/streaming)

Eight is the number of completed **turns** held by the Go process, not the number of raw messages or tokens. A turn can hold a user message, tool proposals, multiple tool results, and an assistant reply. The next request includes up to eight earlier turns and the new message. ToolCall requests `num_ctx: 4096`. Ollama can trim older messages when the rendered prompt exceeds the window. A focused tool retry sends just the new request. The app keeps this history in memory and `/clear` resets it. [Ollama context length](https://docs.ollama.com/context-length)

`/model` uses `GET /api/tags` and `POST /api/show` to filter installed models for tool support. It skips cloud tags and entries with remote metadata. Selecting a model changes later requests in the current session. `/trace-thinking` changes the next request's `think` flag. Thinking is off by default. [Ollama model details](https://docs.ollama.com/api-reference/show-model-details) · [Ollama thinking](https://docs.ollama.com/capabilities/thinking)

## Native handlers

### macOS

`open -a` uses Launch Services to identify an installed application. `osascript` reads and adjusts the system volume and mute status, and `pmset -g batt` reads battery data. The cgo brightness handler identifies the active built-in display with Core Graphics and resolves DisplayServices brightness symbols at runtime. DisplayServices is private and can vary across macOS releases. A build without cgo still runs the other tools.

### Windows

The Go backend runs signed-in user's Start menu, brightness, and volume operations in Windows PowerShell 5.1. It resolves PowerShell from the Windows system directory. The static scripts are embedded in the executable and passed using PowerShell's UTF-16LE `-EncodedCommand` format. Tool arguments are data in the child process's environment. The subprocess has a context deadline.

- App lookup matches the Start menu display name with `Get-StartApps`. It submits the resulting AppID to Explorer under `shell:AppsFolder`. The shell handles desktop and packaged apps registered there. A launch message confirms submission to the shell. [Microsoft AppIDs](https://learn.microsoft.com/en-us/windows/configuration/store/find-aumid)
- Brightness reads the active `WmiMonitorBrightness` instance and matches its `InstanceName` to `WmiMonitorBrightnessMethods` in `root/WMI`. The handler calls `WmiSetBrightness` and checks its return code. Driver support determines available displays and levels. [WMI monitor brightness](https://learn.microsoft.com/en-us/windows/win32/wmicoreprov/wmimonitorbrightness) · [WmiSetBrightness](https://learn.microsoft.com/en-us/windows/win32/wmicoreprov/wmisetbrightness-method-in-class-wmimonitorbrightnessmethods)
- Volume activates `IAudioEndpointVolume` on the default multimedia render endpoint. The bundled C# interop adapter uses the SDK's vtable order and checks HRESULTs. It reads normalized volume, adjusts or sets it, or changes mute, and reports the read-back level. [Windows endpoint volume](https://learn.microsoft.com/en-us/windows/win32/api/endpointvolume/nn-endpointvolume-iaudioendpointvolume)
- Battery reads Win32 `GetSystemPowerStatus` from Go. It handles both unknown percentages and devices with no battery. [Windows power status](https://learn.microsoft.com/en-us/windows/win32/api/winbase/nf-winbase-getsystempowerstatus)

## Cancellation and shutdown

Each turn runs with a context. While processing, Ctrl+C cancels that context and the HTTP stream or native child command. With no turn in progress, Ctrl+C exits. An interrupt from the operating system also cancels the application context.

Before the first chat call for a model the session checks `/api/ps`. It marks the requested model as session-owned when that check succeeds and the model is absent. The client gives owned models a two-minute idle lifetime. At exit it waits for canceled chat requests to finish locally, then sends an empty `/api/generate` request with `keep_alive: 0` for each owned model. A model already loaded at first use stays resident under its existing Ollama settings. The expiry covers abrupt termination, and cleanup failures are reported to stderr. This is session bookkeeping on a shared daemon, so a model can have other consumers after the initial check. [Ollama model lifetime](https://docs.ollama.com/faq#how-do-i-keep-a-model-loaded-in-memory-or-make-it-unload-immediately)

## Extending ToolCall

1. Add a narrow tool name, description, and argument schema in `ollama.go`.
2. Decode and validate it in `controls.go`. Keep the model-facing schema stable across platforms where the action has the same meaning.
3. Implement the native handlers in platform files. Pass user text as arguments or data. For a capability that exists on only one host, give the other host a clear availability error.
4. Verify the call with `-dry-run -ask`, and add a focused regression test for input validation or streaming when needed. Then verify the actual operating system behavior on hardware.

The Go unit tests use a mock Ollama HTTP transport. GitHub Actions verifies the Go module on macOS and Windows, parses the Windows PowerShell scripts, and compiles the audio interop on Windows. Desktop app launch, volume, and laptop panel tests still require a signed-in hardware session.


## Verification on a new machine

Follow [Check this laptop](README.md#check-this-laptop). When helping someone remotely, report the OS and architecture, build and test results, Ollama availability, dry-run results, and any live operations that were actually verified. Windows CI checks compilation and PowerShell syntax, including the audio interop adapter. Actual launch, output volume, and laptop brightness depend on the signed-in desktop session, Windows policy, and drivers.

Changes under `ToolCall/` trigger the verification workflow. Successful builds from `main` publish platform ZIPs in a commit-tagged GitHub Release. Pull requests run checks without publishing.
