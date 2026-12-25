//go:build cgo

package main

/*
#cgo LDFLAGS: -framework CoreGraphics
#include <CoreGraphics/CoreGraphics.h>
#include <dlfcn.h>

typedef int (*get_brightness)(CGDirectDisplayID, float *);
typedef int (*set_brightness)(CGDirectDisplayID, float);

// Return codes distinguish an absent panel, an unavailable API, and an OS error.
static int brightness(int write, float *level) {
	CGDirectDisplayID displays[16];
	uint32_t count = 0;
	if (CGGetActiveDisplayList(16, displays, &count) != kCGErrorSuccess) {
		return 3;
	}
	CGDirectDisplayID panel = kCGNullDirectDisplay;
	for (uint32_t i = 0; i < count; i++) {
		if (CGDisplayIsBuiltin(displays[i])) {
			panel = displays[i];
			break;
		}
	}
	if (panel == kCGNullDirectDisplay) {
		return 1;
	}

	void *lib = dlopen("/System/Library/PrivateFrameworks/DisplayServices.framework/DisplayServices", RTLD_LAZY | RTLD_LOCAL);
	if (lib == NULL) {
		return 2;
	}
	int result = 2;
	if (write) {
		set_brightness set = (set_brightness)dlsym(lib, "DisplayServicesSetBrightness");
		if (set != NULL) {
			result = set(panel, *level) == 0 ? 0 : 3;
		}
	} else {
		get_brightness get = (get_brightness)dlsym(lib, "DisplayServicesGetBrightness");
		if (get != NULL) {
			result = get(panel, level) == 0 ? 0 : 3;
		}
	}
	dlclose(lib);
	return result;
}
*/
import "C"

import (
	"context"
	"errors"
	"fmt"
	"math"
)

func displayBrightness(ctx context.Context, args levelArgs) (string, error) {
	var level C.float
	if args.Action != "set" {
		if err := brightnessError(C.brightness(0, &level)); err != nil {
			return "", err
		}
	}
	if args.Action != "get" {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		target := args.target(brightnessPercent(level))
		level = C.float(target) / 100
		if err := brightnessError(C.brightness(1, &level)); err != nil {
			return "", err
		}
		return fmt.Sprintf("Set built-in display brightness to %d%%.", target), nil
	}
	return fmt.Sprintf("Built-in display brightness is %d%%.", brightnessPercent(level)), nil
}

func brightnessPercent(level C.float) int {
	return int(math.Round(float64(level) * 100))
}

func brightnessError(code C.int) error {
	switch code {
	case 0:
		return nil
	case 1:
		return errors.New("no active built-in display found")
	case 2:
		return errors.New("brightness control is unavailable on this macOS version")
	default:
		return errors.New("macOS could not access the built-in display brightness")
	}
}
