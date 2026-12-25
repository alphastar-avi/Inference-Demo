package main

import (
	"context"
	_ "embed"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

//go:embed windows/open_app.ps1
var openAppScript string

//go:embed windows/brightness.ps1
var brightnessScript string

//go:embed windows/volume.ps1
var volumeScript string

func openApp(ctx context.Context, name string) (string, error) {
	return runPowerShell(ctx, openAppScript, "TOOLCALL_APP_NAME="+name)
}

func displayBrightness(ctx context.Context, args levelArgs) (string, error) {
	return runWindowsLevel(ctx, brightnessScript, args)
}

func outputVolume(ctx context.Context, args levelArgs) (string, error) {
	return runWindowsLevel(ctx, volumeScript, args)
}

func runWindowsLevel(ctx context.Context, script string, args levelArgs) (string, error) {
	action, amount := args.Action, 0
	switch action {
	case "up", "down":
		action, amount = "step", args.delta()
	case "set":
		amount = args.target(0)
	}
	return runPowerShell(ctx, script, "TOOLCALL_ACTION="+action, "TOOLCALL_AMOUNT="+strconv.Itoa(amount))
}

func runPowerShell(ctx context.Context, script string, env ...string) (string, error) {
	system, err := windows.GetSystemDirectory()
	if err != nil {
		return "", fmt.Errorf("find Windows system directory: %w", err)
	}
	const setup = "$ErrorActionPreference = 'Stop'\n[Console]::OutputEncoding = [System.Text.UTF8Encoding]::new($false)\ntry {\n"
	const onError = "\n} catch {\n    [Console]::Error.WriteLine($_.Exception.GetBaseException().Message)\n    exit 1\n}\n"
	// EncodedCommand expects UTF-16LE. The script is bundled with ToolCall,
	// and model-provided values are passed separately in the child environment.
	wide := utf16.Encode([]rune(setup + script + onError))
	data := make([]byte, 0, len(wide)*2)
	for _, value := range wide {
		data = binary.LittleEndian.AppendUint16(data, value)
	}
	path := filepath.Join(system, "WindowsPowerShell", "v1.0", "powershell.exe")
	cmd := exec.CommandContext(ctx, path, "-NoLogo", "-NoProfile", "-NonInteractive", "-Sta",
		"-OutputFormat", "Text", "-EncodedCommand", base64.StdEncoding.EncodeToString(data))
	cmd.Env = append(cmd.Environ(), env...)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
	return commandOutput(ctx, cmd)
}

type systemPowerStatus struct {
	acLineStatus   byte
	batteryFlag    byte
	batteryPercent byte
	systemStatus   byte
	lifeTime       uint32
	fullLifeTime   uint32
}

var getSystemPowerStatus = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetSystemPowerStatus")

func batteryStatus(_ context.Context) (string, error) {
	var state systemPowerStatus
	ok, _, err := getSystemPowerStatus.Call(uintptr(unsafe.Pointer(&state)))
	if ok == 0 {
		return "", fmt.Errorf("read Windows power status: %w", err)
	}
	source := "power source unknown"
	switch state.acLineStatus {
	case 0:
		source = "battery power"
	case 1:
		source = "AC power"
	}
	if state.batteryFlag != 255 && state.batteryFlag&128 != 0 {
		return fmt.Sprintf("No system battery. Power source is %s.", source), nil
	}
	if state.batteryPercent > 100 {
		return fmt.Sprintf("Battery percentage unavailable. Power source is %s.", source), nil
	}
	status := fmt.Sprintf("Battery is at %d%% on %s.", state.batteryPercent, source)
	if state.batteryFlag != 255 && state.batteryFlag&8 != 0 {
		status += " Charging."
	}
	return status, nil
}
