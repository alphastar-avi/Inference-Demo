# Agent setup for the inference course

Run this guide from the [Inference-Demo repository](https://github.com/alphastar-avi/Inference-Demo). Reuse an existing checkout or download it if missing. Run the checks yourself when you have terminal access. Report anything blocked and keep checking the remaining labs.

## 1. Check the machine and estimate setup

Identify the OS, version, CPU architecture, shell, RAM, and free disk. On macOS use `sw_vers`, `uname -m`, and `df -h .`. In Windows PowerShell use `Get-CimInstance Win32_OperatingSystem`, `[System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture`, and `Get-PSDrive -PSProvider FileSystem`. The full desktop lab targets macOS and Windows. On Linux, check OpenCode and the benchmark and mark ToolCall desktop support unavailable.

Check `go version`, `ollama --version`, `opencode --version`, and whether `qwen3:0.6b` appears in `ollama list` if its server is already running. Before installing, tell the student what is ready, what is missing, and how long it is likely to take. A warm setup may take 5–10 minutes to verify. Allow roughly 15–30 minutes for a fresh setup, longer for slow downloads or platform tooling. The model download is about 522 MB. Keep vLLM out of this estimate.

## 2. Install missing prerequisites

| Requirement | Install and verify |
| --- | --- |
| Go 1.26+ | Use the [Go installer](https://go.dev/doc/install) for the OS and CPU. Reopen the terminal if needed and rerun `go version`. ToolCall sets this course minimum. |
| Ollama | Use the [Ollama installer](https://ollama.com/download). Start the app or run `ollama serve` in a separate terminal, then run `ollama pull qwen3:0.6b` once if the tag is missing. Recheck `ollama list`. |
| OpenCode v2 | With Node.js and npm installed, run `npm install -g @opencode/cli`, or use `npm.cmd` on Windows if the PowerShell shim is blocked. The [standalone CLI](https://opencode.ai/docs/#cli) also works without npm. Verify with `opencode --version`. |
| macOS build tools | If `xcode-select -p` fails, use `xcode-select --install` for the ToolCall source build. Windows needs no C compiler for ToolCall. |

Use the system's available installer or ask when an installer needs the user to complete an interactive step. Reuse installed versions that satisfy the requirement.

## 3. Start the local test endpoints

Use the regular Ollama API at `http://127.0.0.1:11434` for ToolCall. Labs 1 and 2 use the separate instance at `http://127.0.0.1:11435`. Use two slots and 8,192 tokens of context for that instance, following the [OpenCode lab's macOS or PowerShell commands](hands-on-01-opencode/README.md). It can reuse the model download when both servers use the same account and model store.

Check both ports with `curl -fsS --max-time 3 http://127.0.0.1:11434/v1/models` and the same command on `11435`. Use `curl.exe` in Windows PowerShell. Confirm the JSON lists `qwen3:0.6b`. Reuse a compatible running server. If a port is occupied by something else, identify it and report the conflict before changing anything. ToolCall currently connects to port `11434`.

## 4. Verify each hands-on

Run commands from the stated folder, relative to the repository root. Check the response and the exit code.

| Lab | Run and verify | How to start later |
| --- | --- | --- |
| **1 · OpenCode** | From `hands-on-01-opencode/`, run `opencode run --standalone --model ollama-qwen/qwen3:0.6b "Reply with a short greeting. Do not use tools."` Expect a response from the selected model. If the CLI lacks this flag, use the interactive `/models` flow. If the model is unavailable, check that OpenCode loaded the lab config and that the endpoint lists the model. | From that folder run `opencode`, then choose **Ollama Qwen** in `/models`. |
| **2 · Benchmark** | From `benchmark/`, run `go run . -url http://127.0.0.1:11435 -model qwen3:0.6b -max 2`. Expect two result rows and zero request errors. | Rerun the same command or run `go run .` and enter port `11435` at the prompt. |
| **3 · ToolCall** | From `ToolCall/`, run the platform's build and dry-run commands below. Expect a validated `open_app` call for the requested app. Ask before testing live desktop controls. | Run `./toolcall` on macOS or `.\toolcall.exe` on Windows from `ToolCall/`. |

**ToolCall on macOS**

```sh
go build -o toolcall .
./toolcall -dry-run -ask 'Open Safari'
```

**ToolCall on Windows PowerShell**

```powershell
go build -o toolcall.exe .
.\toolcall.exe -dry-run -ask 'Open Notepad'
```

Report one short line per lab with **Pass**, **Blocked**, or **Untested**, what happened, and its launch command. An API check alone does not verify OpenCode, and a successful ToolCall dry run does not verify physical desktop controls. Tell the student which Ollama servers are still running and which ports they need.

## Optional · vLLM

Ask whether the student wants to try vLLM after the Ollama checks. All three labs can use Ollama. vLLM typically requires more setup and compute, including a supported GPU and enough memory for model weights and the KV cache. On Windows use WSL2 with compatible GPU support. Use the [optional vLLM instructions](hands-on-01-opencode/README.md#optional--serve-with-vllm) and [GPU prerequisites](https://docs.vllm.ai/en/stable/getting_started/installation/gpu/) if the student opts in.

1. **Install vLLM separately** in a GPU-compatible Python environment. Follow the [vLLM install instructions](https://docs.vllm.ai/en/stable/getting_started/quickstart/) for your hardware, then check `vllm --version`. The Ollama model store is separate from the Hugging Face model files used by this lab.
2. **Prepare the model weights.** For a classroom run, download them ahead of time with the [Hugging Face CLI](https://huggingface.co/docs/huggingface_hub/guides/cli). Run this from the same directory where you will launch `vllm serve`.

   ```sh
   hf download Qwen/Qwen3-0.6B --local-dir ./model-cache/models/Qwen--Qwen3-0.6B
   ```

   You can also pass `Qwen/Qwen3-0.6B` to `vllm serve` and let it download and cache the weights on first startup.
3. **Start and check the server.** Use the lab's serve command and wait for `http://127.0.0.1:8000/v1/models` to list `qwen3-0.6b`. OpenCode and the benchmark can use that endpoint. ToolCall uses Ollama's native API.
