# Hands-On 2 · Local inference benchmark

Start Ollama in one terminal and run the benchmark in another. Both the binary and `go run .` connect to an already running server.

[Install Ollama](https://ollama.com/download) and extract the [benchmark ZIP](https://github.com/alphastar-avi/Inference-Demo/releases?q=benchmark-) for your OS and CPU. The binary runs without Go.

## Before class

With the regular Ollama app running, download the model once from either macOS Terminal or Windows PowerShell.

```sh
ollama pull qwen3:0.6b
```

The benchmark server can reuse that download when it runs as the same user with the same model store. During the exercise, set `OLLAMA_HOST` in the server terminal. The benchmark uses `-url http://127.0.0.1:11435` to reach it.

## macOS

**Terminal 1 · Start Ollama on port 11435 with two slots**

```sh
OLLAMA_HOST=127.0.0.1:11435 OLLAMA_NUM_PARALLEL=2 OLLAMA_CONTEXT_LENGTH=4096 ollama serve
```

**Terminal 2 · Run from the extracted ZIP folder**

```sh
chmod +x inference-benchmark
./inference-benchmark -url http://127.0.0.1:11435 -model qwen3:0.6b -max 2
```

## Windows PowerShell

**Terminal 1 · Start Ollama on port 11435 with two slots**

```powershell
$env:OLLAMA_HOST = '127.0.0.1:11435'
$env:OLLAMA_NUM_PARALLEL = '2'
$env:OLLAMA_CONTEXT_LENGTH = '4096'
ollama serve
```

**Terminal 2 · Run from the extracted ZIP folder**

```powershell
.\inference-benchmark.exe -url http://127.0.0.1:11435 -model qwen3:0.6b -max 2
```

Press Ctrl+C in Terminal 1 to stop the server you started.

## Benchmark options

| Option | What to enter |
| --- | --- |
| `-url` | Use `http://127.0.0.1:11435` for the server above. Plain Ollama usually listens on `11434`, the client's interactive default. |
| `-model` | Use `qwen3:0.6b` for this exercise, or enter the exact ID from the server's `/v1/models` endpoint. |
| `-max` | Enter `1` to `8`. The client tests each level from 1 through that number. The default is 2. |

If you launch without flags, type the URL for port `11435` at the endpoint prompt. For source runs with Go 1.22+, use the same flags from the repository's `benchmark` folder.

```sh
go run . -url http://127.0.0.1:11435 -model qwen3:0.6b -max 2
```

**Try queueing.** Keep Ollama at two slots and change the client to `-max 3`. The client sends three requests together at the last level. One can wait while two run. To test four slots, stop and restart the server with `OLLAMA_NUM_PARALLEL` set to 4.

**Read the result.** TTFT is time to first output. ITL estimates time per subsequent token. The bars show output tokens per second. Overlap counts bursts where all responses streamed at the same time. Some streams can overlap even when the whole burst does not.

### Check the port

On macOS, use `lsof -nP -iTCP:11435 -sTCP:LISTEN`. In Windows PowerShell, use `Get-NetTCPConnection -LocalPort 11435 -State Listen -ErrorAction SilentlyContinue`. If a process already owns the port, verify it or choose a spare port and use that port in both terminals. To stop the regular Ollama desktop server, quit the app from the macOS menu bar or the Windows system tray.

## Additional notes for agents

- The Go client sends short, streaming chat requests to `/v1/chat/completions`. It warms up once and sends two bursts per concurrency level. It never manages the server. See [architecture](architecture.md) and the [agent setup guide](setup.md).
- For vLLM on a supported Linux GPU machine, see the [installation guide](https://docs.vllm.ai/en/stable/getting_started/quickstart/). Then run `vllm serve Qwen/Qwen3-0.6B --host 127.0.0.1 --port 8000 --max-model-len 2048 --max-num-seqs 8` and pass `-url http://127.0.0.1:8000 -model Qwen/Qwen3-0.6B` to the client. vLLM downloads the model on first use. You can also pass a local model folder and set `--served-model-name Qwen/Qwen3-0.6B`. Tool parsing is unnecessary for this benchmark.
- For a separate Qwen3 tool-calling demo on vLLM, append `--enable-auto-tool-choice --tool-call-parser hermes`. [Qwen function calling](https://qwen.readthedocs.io/en/stable/framework/function_call.html)
