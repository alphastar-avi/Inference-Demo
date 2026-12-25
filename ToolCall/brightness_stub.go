//go:build !darwin || !cgo

package main

import (
	"context"
	"errors"
)

func displayBrightness(context.Context, levelArgs) (string, error) {
	return "", errors.New("brightness control requires a macOS build with cgo enabled")
}
