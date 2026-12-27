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
vllm serve Qwen/Qwen3-0.6B --host 127.0.0.1 --port 8000 --max-model-len 2048
```

vLLM downloads the Hugging Face model on first use and reuses the cache. To pick a cache directory, append `--download-dir "$HOME/models/cache"`. To serve a specific folder instead, use [hf download](https://huggingface.co/docs/huggingface_hub/guides/cli) in the same environment.

```sh
hf download Qwen/Qwen3-0.6B --local-dir "$HOME/models/qwen3"
vllm serve "$HOME/models/qwen3" --served-model-name Qwen/Qwen3-0.6B --host 127.0.0.1 --port 8000 --max-model-len 2048
```

For a separate [Qwen3 tool-calling demo](https://qwen.readthedocs.io/en/stable/framework/function_call.html), append `--enable-auto-tool-choice --tool-call-parser hermes` to the serve command. This benchmark sends plain chat requests. Neither server needs tool parsing for it.

## Read the table

Each row runs two bursts of C simultaneous requests after one shared warm-up. At maximum 2 that means 1 warm-up + 2 single requests + 4 paired requests. Ctrl+C cancels the run.

- **TTFT** measures time to first generated text, including reasoning. **ITL** estimates milliseconds per subsequent output token. **Total** includes stream completion. All three are averages over valid samples.
- **Err** is the percentage of attempted requests that failed. **tok/s** is aggregate successful output tokens per wall second. The longest bar represents the highest throughput measured in that run.
- **Overlap** counts bursts where all output intervals intersect, out of bursts with enough streaming events to measure. A dash indicates no comparable bursts.
- **Suggested concurrency** favors responsive output. It requires zero errors, bounded latency and over 5% additional throughput to move up. Repeat before drawing conclusions. This tiny test cannot establish hardware capacity or compare different weight formats fairly.

[Measurement details](architecture.md) · [Agent setup](setup.md) · Run tests with `go test ./...`.

## Compare Ollama with one and two slots

Use a second terminal and a spare port to leave your usual Ollama server running. The shell example below keeps context length constant and sets parallel slots on the server process. Check that the model is already downloaded.

```sh
OLLAMA_HOST=127.0.0.1:11435 OLLAMA_NUM_PARALLEL=1 OLLAMA_CONTEXT_LENGTH=4096 ollama serve
```

In another terminal, run from the benchmark folder.

```sh
go run . -url 127.0.0.1:11435 -model qwen3:0.6b -max 2
```

Stop the server you started with Ctrl+C, change `OLLAMA_NUM_PARALLEL=1` to `2`, and repeat the same benchmark several times. With one slot, the second request waits. With two slots, the runner can generate for both in one batch. Slots also increase context memory use. [Ollama FAQ](https://docs.ollama.com/faq)

vLLM also batches requests. Its scheduler can change which requests share each generation step as requests arrive and finish, subject to sequence, token and memory limits. It can also mix chunks of new prompt work with token generation for active requests. This two-request benchmark shows output overlap. It does not compare scheduler behavior under sustained traffic. [vLLM scheduler options](https://docs.vllm.ai/en/stable/api/vllm/config/scheduler/)
