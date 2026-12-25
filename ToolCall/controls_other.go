//go:build !darwin && !windows

package main

import (
	"context"
	"errors"
)

var errUnsupportedPlatform = errors.New("system controls require macOS or Windows")

func openApp(context.Context, string) (string, error) {
	return "", errUnsupportedPlatform
}

func displayBrightness(context.Context, levelArgs) (string, error) {
	return "", errUnsupportedPlatform
}

func outputVolume(context.Context, levelArgs) (string, error) {
	return "", errUnsupportedPlatform
}

func batteryStatus(context.Context) (string, error) {
	return "", errUnsupportedPlatform
}
