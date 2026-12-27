# Local inference benchmark

A short streaming test for a local OpenAI-compatible chat server. Running from source requires Go 1.22+. The release binary runs without Go. Use Ollama on a laptop. Use vLLM to test a GPU server that supports batching.

## Run a release binary

Get the ZIP for your OS and CPU from the [benchmark releases](https://github.com/alphastar-avi/Inference-Demo/releases?q=benchmark-). Extract it, open a terminal in the extracted folder, and start one local inference server as described below.

macOS or Linux

```sh
chmod +x inference-benchmark
./inference-benchmark
```

Windows PowerShell

```powershell
.\inference-benchmark.exe
```

## Run from source

Go starts the benchmark client. Start Ollama or vLLM separately before using either launch method.

From the repository root, with one server below running, enter

```sh
cd benchmark
go run .
```

Press Enter three times for Ollama, `qwen3:0.6b` and maximum concurrency 2. Or skip the prompts with one of these commands.

```sh
go run . -url localhost:11434 -model qwen3:0.6b -max 2
go run . -url localhost:8000 -model Qwen/Qwen3-0.6B -max 2
```

Use the exact model ID from `curl http://127.0.0.1:11434/v1/models` or change the port to 8000. Choose locally stored weights. A loopback server can still forward requests upstream.

## Start one server

### Ollama

[Install Ollama](https://ollama.com/download). The desktop app may already be serving. If `ollama list` cannot connect, start this in another terminal.

```sh
ollama serve
```

Download the model once. The benchmark loads it during warm-up.

```sh
ollama pull qwen3:0.6b
```

Optional interactive check: `ollama run qwen3:0.6b`. Enter `/bye` to leave chat.

### vLLM

This example assumes Linux, a supported NVIDIA GPU, working drivers and [uv](https://docs.astral.sh/uv/getting-started/installation/). See [vLLM installation](https://docs.vllm.ai/en/stable/getting_started/quickstart/) for other hardware. Run in a separate terminal.

```sh
uv venv --python 3.12
source .venv/bin/activate
uv pip install vllm --torch-backend=auto
vllm serve Qwen/Qwen3-0.6B --host 127.0.0.1 --port 8000 --max-model-len 2048 --max-num-seqs 8
```

`--max-model-len 2048` caps prompt plus output tokens per request. `--max-num-seqs 8` caps sequences processed in one scheduler iteration and is optional. Set it to 8 for a controlled sweep through concurrency 8, or to 4 to demonstrate queueing above four. vLLM schedules sequences subject to token and memory budgets. [vLLM engine arguments](https://docs.vllm.ai/en/stable/configuration/engine_args/)

vLLM downloads the Hugging Face model on first use and reuses the cache. To pick a cache directory, append `--download-dir "$HOME/models/cache"`. To serve a specific folder instead, use [hf download](https://huggingface.co/docs/huggingface_hub/guides/cli) in the same environment.

```sh
hf download Qwen/Qwen3-0.6B --local-dir "$HOME/models/qwen3"
vllm serve "$HOME/models/qwen3" --served-model-name Qwen/Qwen3-0.6B --host 127.0.0.1 --port 8000 --max-model-len 2048 --max-num-seqs 8
```

For a separate [Qwen3 tool-calling demo](https://qwen.readthedocs.io/en/stable/framework/function_call.html), append `--enable-auto-tool-choice --tool-call-parser hermes` to the serve command. This benchmark sends plain chat requests. Neither server needs tool parsing for it.

## Read the table

Each row runs two bursts of C simultaneous requests after one shared warm-up. At maximum 2 that means 1 warm-up + 2 single requests + 4 paired requests. Ctrl+C cancels the run.

- **TTFT** measures time to first generated text, including reasoning. **ITL** estimates milliseconds per subsequent output token. **Total** includes stream completion. All three are averages over valid samples.
- **Err** is the percentage of attempted requests that failed. **tok/s** is aggregate successful output tokens per wall second. The longest bar represents the highest throughput measured in that run.
- **Overlap** counts bursts where all output intervals intersect, out of bursts with enough streaming events to measure. A dash indicates no comparable bursts. At concurrency above the server slot count, zero overlap can still mean some requests ran together.
- **Suggested concurrency** favors responsive output. It requires zero errors, bounded latency and over 5% additional throughput to move up. Repeat before drawing conclusions. This tiny test cannot establish hardware capacity or compare different weight formats fairly.

[Measurement details](architecture.md) · [Agent setup](setup.md) · Run tests with `go test ./...`.


## Ollama benchmark server

Plain `ollama serve` listens on port 11434 by default and uses the backend's default slot count. Most backends default to one. MLX on Metal may choose a count based on memory. An existing Ollama desktop process can already own that port.

For the benchmark, start with **four slots** on a separate port. These settings apply to this server process.

```sh
OLLAMA_HOST=127.0.0.1:11435 OLLAMA_NUM_PARALLEL=4 OLLAMA_CONTEXT_LENGTH=4096 ollama serve
```

In PowerShell, set the same three environment variables before starting the server.

```powershell
$env:OLLAMA_HOST = '127.0.0.1:11435'
$env:OLLAMA_NUM_PARALLEL = '4'
$env:OLLAMA_CONTEXT_LENGTH = '4096'
ollama serve
```

From another terminal, run one sweep through concurrency 1, 2 and 3. Use `-max 8` to include queueing above four slots.

```sh
go run . -url 127.0.0.1:11435 -model qwen3:0.6b -max 3
```

`-max` controls how many requests the client sends together. `OLLAMA_NUM_PARALLEL` caps how many requests a loaded model can process together. With one slot the rest wait. With two or four, the runner can batch up to that many. Extra slots grow the context cache, so start with fewer for larger models. To compare server settings, stop the test server, restart it with 1 or 2 slots, and rerun the same sweep. [Ollama FAQ](https://docs.ollama.com/faq)

### Find and stop a server

On macOS, check the Ollama API and identify the process listening on each port.

```sh
curl -fsS http://127.0.0.1:11434/api/version
curl -fsS http://127.0.0.1:11435/api/version
lsof -nP -iTCP:11434 -sTCP:LISTEN
lsof -nP -iTCP:11435 -sTCP:LISTEN
```

For a server you started in a terminal, press Ctrl+C in that terminal. If it was backgrounded, verify the PID from `lsof` with `ps -p PID -o pid,ppid,command`, then run `kill PID` with that number. For the desktop-managed server, quit Ollama from the menu bar. `ollama stop qwen3:0.6b` unloads the model from the default server while keeping the API up.
