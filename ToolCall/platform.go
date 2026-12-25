package main

import (
	"runtime"
	"strings"
)

func platformName() string {
	switch runtime.GOOS {
	case "darwin":
		return "macOS"
	case "windows":
		return "Windows"
	default:
		return runtime.GOOS
	}
}

func platformPrompt(prompt string) string {
	if runtime.GOOS == "windows" {
		return strings.NewReplacer("macOS", "Windows", "Mac's", "PC's").Replace(prompt)
	}
	return prompt
}

func exampleApp() string {
	if runtime.GOOS == "windows" {
		return "Notepad"
	}
	return "Safari"
}
