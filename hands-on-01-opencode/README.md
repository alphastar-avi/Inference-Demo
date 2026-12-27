# Hands-On 1 · Run a local LLM in OpenCode

Use Ollama for the laptop exercise. vLLM is optional. Both providers are in [opencode.jsonc](opencode.jsonc), which OpenCode reads from this folder.

## 1. Install and download once

Install [Ollama](https://ollama.com/download). With the regular Ollama app running, download the model from Terminal or PowerShell.

```sh
ollama pull qwen3:0.6b
```

On macOS or Windows with Node.js and npm installed, install OpenCode v2.

```sh
npm install -g @opencode/cli
opencode --version
```

The npm package publishes native Windows x64 and ARM64 binaries. If PowerShell blocks the npm shim, run `npm.cmd install -g @opencode/cli`. If npm is unavailable, download the standalone CLI for your CPU, extract it, and add the folder containing `opencode.exe` to your user PATH. Open a new PowerShell window and run `opencode --version`. [OpenCode downloads](https://opencode.ai/docs/#cli)

## 2. Start Ollama with 8K context

Run this in a dedicated terminal. The server reuses the downloaded weights when it runs under the same user and model store. Port `11435` lets the usual Ollama app stay on `11434`.

**macOS**

```sh
OLLAMA_HOST=127.0.0.1:11435 OLLAMA_NUM_PARALLEL=2 OLLAMA_CONTEXT_LENGTH=8192 ollama serve
```

**Windows PowerShell**

```powershell
$env:OLLAMA_HOST = '127.0.0.1:11435'
$env:OLLAMA_NUM_PARALLEL = '2'
$env:OLLAMA_CONTEXT_LENGTH = '8192'
ollama serve
```

From another terminal, check `curl http://127.0.0.1:11435/v1/models` (use `curl.exe` in PowerShell). Look for `qwen3:0.6b`. Ollama exposes tool calling for this model without a parser flag. Keep the chat short for this model and context size. [Ollama context settings](https://docs.ollama.com/context-length)

## 3. Open OpenCode and chat

In a second terminal, go to the folder where you cloned Inference-Demo. From the repository root, the same commands work in Terminal and PowerShell.

```sh
cd hands-on-01-opencode
opencode
```

Type `/models`, select **Qwen 3 0.6B (Ollama)** under **Ollama Qwen**, and send a short prompt such as “What is a context window? Answer in one sentence.”

OpenCode picks up the bundled config in this directory. It declares the Ollama model explicitly as `ollama-qwen/qwen3:0.6b`. To use it in another project, run the matching copy command **from this lab folder** and substitute your project's path.

```sh
cp -n opencode.jsonc /path/to/project/opencode.jsonc
```

```powershell
$projectConfig = 'C:\path\to\project\opencode.jsonc'
if (-not (Test-Path -LiteralPath $projectConfig)) {
    Copy-Item -LiteralPath .\opencode.jsonc -Destination $projectConfig
}
```

If the other project already has `opencode.json` or `opencode.jsonc`, merge the two provider entries into the existing `providers` object instead. Launch OpenCode from that project's root. The usual user config is `~/.config/opencode/opencode.jsonc` on macOS and `%USERPROFILE%\.config\opencode\opencode.jsonc` on Windows. [OpenCode config locations and precedence](https://opencode.ai/docs/config/)

## Optional · Serve with vLLM

Use Linux with a supported GPU. On Windows, run vLLM in WSL2 with GPU support. Use the same environment for OpenCode if the Windows client cannot reach the WSL server on localhost. [vLLM GPU setup](https://docs.vllm.ai/en/stable/getting_started/installation/gpu/)

Run from the directory containing `model-cache`, after activating the environment where vLLM is installed.

```sh
vllm serve ./model-cache/models/Qwen--Qwen3-0.6B \
  --host 127.0.0.1 --port 8000 \
  --served-model-name qwen3-0.6b --max-model-len 8000 \
  --enable-auto-tool-choice --tool-call-parser hermes --reasoning-parser qwen3
```

If you have no local model folder, use `Qwen/Qwen3-0.6B` in its place to download from Hugging Face on first use. Keep `--served-model-name qwen3-0.6b` so it matches the bundled config. Check `http://127.0.0.1:8000/v1/models`, then select **Local vLLM** in `/models`. Use a vLLM version that supports the Qwen3 reasoning parser. [Tool calling](https://docs.vllm.ai/en/stable/features/tool_calling/) · [Reasoning parsers](https://docs.vllm.ai/en/stable/features/reasoning_outputs/)
