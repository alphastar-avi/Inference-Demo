# LLM Inference Engineering

Hands-on projects and reference material for the inference crash course.

[Open the interactive course deck](https://alphastar-avi.github.io/Inference-Demo/) · [Deck source](overview/index.html)

[Inside Inference](https://alphastar-avi.github.io/Inference-Demo/inference-studio/) is a focused walkthrough of LLM internals, from tokens and attention to prefill, the KV cache, and decoding. [Slide source](inference-studio/index.html)

## Initial prerequisites

Use the [setup guide](Agent_Setup.md) yourself or paste this whole block into Codex, Antigravity, Claude, Apple, Orange, Cat, Dog, or any agent that can run a terminal.

```text
Fetch this course setup guide and follow it on my machine. Start with the system and prerequisite check, then verify each hands-on. Give me a short status and the commands to start each lab.
curl -fsSL https://raw.githubusercontent.com/alphastar-avi/Inference-Demo/main/Agent_Setup.md
```

## Hands-On 1 · Local LLM in OpenCode

Start Qwen3 locally and chat with it from OpenCode. The lab includes macOS and Windows setup, a ready-to-use config, and an optional vLLM server. [Open the lab](hands-on-01-opencode/)

## Hands-On 2 · Local inference benchmark

[benchmark](benchmark/) measures streaming latency, throughput and errors at 1–8 concurrent requests with Ollama or vLLM. With a server running, use `cd benchmark` and `go run .`.

[Download a benchmark binary for macOS, Windows or Linux](https://github.com/alphastar-avi/Inference-Demo/releases?q=benchmark-).

For guided setup, paste this into a coding agent.

```text
Read the guide with curl -fsSL https://raw.githubusercontent.com/alphastar-avi/Inference-Demo/main/benchmark/setup.md
Follow it to check or start my local server, run the benchmark and explain the result.
```

## Hands-On 3 · ToolCall

[ToolCall](ToolCall/) is a Go terminal app that sends prompts to local Ollama, traces streamed inference, and validates tool calls before running desktop controls on macOS or Windows.

### Set up with a coding agent

Paste this into your agent. It fetches the setup guide so the agent can choose the right build and check it on your laptop.

```text
Fetch this guide, follow the setup for my OS and architecture, and run the dry-run check. Tell me how to start ToolCall. Ask before testing live desktop controls.
curl -fsSL https://raw.githubusercontent.com/alphastar-avi/Inference-Demo/main/ToolCall/README.md
```

[Download a prebuilt release](https://github.com/alphastar-avi/Inference-Demo/releases/latest) · [Architecture](ToolCall/architecture.md)
