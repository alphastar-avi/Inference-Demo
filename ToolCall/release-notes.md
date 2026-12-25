ToolCall is the hands-on inference demo. Chat with local Ollama, inspect streamed timing and tool calls, and run validated desktop controls.

Install and start [Ollama](https://ollama.com/download), then run `ollama pull qwen3:0.6b`. These ZIPs contain the executable and require no Go installation. Choose ARM64 for Apple silicon or Windows on ARM. Choose x64 for Intel Macs or Intel/AMD Windows PCs.

### macOS

In the directory containing the downloaded ZIP, run these commands. For Intel, change the archive name to `toolcall-macos-x64.zip`.

```sh
unzip toolcall-macos-arm64.zip -d toolcall-bin
cd toolcall-bin
chmod +x toolcall
./toolcall
```

The binary is not Apple-notarized. If macOS blocks it, verify the download and use Apple's per-app **Open Anyway** instructions or build from source. [Apple Gatekeeper instructions](https://support.apple.com/en-us/102445)

### Windows

In PowerShell, run these commands from the download directory. On Windows ARM64, change the archive name to `toolcall-windows-arm64.zip`.

```powershell
Expand-Archive .\toolcall-windows-x64.zip -DestinationPath .\toolcall-bin
Set-Location .\toolcall-bin
.\toolcall.exe
```

Try a dry run before using live controls. The Windows build and script checks run on GitHub. Brightness, audio, and app launch still depend on your desktop session and hardware. [Setup and laptop checks](https://github.com/alphastar-avi/Inference-Demo/tree/main/ToolCall)
