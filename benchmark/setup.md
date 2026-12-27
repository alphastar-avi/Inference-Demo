# Run the local benchmark with a coding agent

1. Use the existing Inference-Demo checkout if available. Otherwise run `git clone https://github.com/alphastar-avi/Inference-Demo.git`. Enter its `benchmark` directory. Read README.md for [installation and server commands](https://github.com/alphastar-avi/Inference-Demo/blob/main/benchmark/README.md). Use the release binary or check `go version` for Go 1.22+ when running from source.
2. Check the local servers with `curl -fsS --max-time 3 http://127.0.0.1:11434/v1/models` and the same command on ports 11435 and 8000. In Windows PowerShell use curl.exe. Honor the user's server and model choice. If exactly one server is ready with a suitable local model, use it. Otherwise ask which server and model to use. Recommend Ollama on laptops. Avoid cloud models.
3. If the chosen server is down, check for its executable and required hardware. Ask before installing software or downloading missing weights. Use the README commands to start only the chosen server in a separate managed process. For a new Ollama benchmark server, use two slots and port 11435 if it is free. Keep it on loopback. Reuse an existing server, never replace a process on an occupied port. Poll /v1/models until ready for up to two minutes. On failure, report the startup log and stop. Verify the exact served ID.
4. Use the requested maximum from 1 to 8 or default to 2. Run `go run . -url http://127.0.0.1:11435 -model qwen3:0.6b -max 2` with the verified URL, ID and maximum. For an interactive run let the user enter `go run .` instead.
5. Show the actual table, recommendation and any failure. Explain the trade-off between throughput and first output latency. Stop only a server you started for this run unless asked to keep it. Leave pre-existing services alone.

## Optional · vLLM preparation

If the user chooses vLLM, install it separately in a compatible GPU Python environment. Its Hugging Face weights are separate from models downloaded with `ollama pull`. Follow the [course vLLM setup](../Agent_Setup.md#optional--vllm) to pre-download the model or let `vllm serve` fetch it on first startup. Start the benchmark after `/v1/models` lists the model.
