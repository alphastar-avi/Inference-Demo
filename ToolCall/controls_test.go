package main

import (
	"context"
	"encoding/json"
	"testing"
)

func TestExecuteDryRun(t *testing.T) {
	cases := []struct {
		name string
		args string
		want string
	}{
		{"open_app", `{"name":"Safari"}`, `open_app {"name":"Safari"}`},
		{"open_app", `{"name":"/Applications/Safari.app"}`, ""},
		{"open_app", `{"name":"-a Safari"}`, ""},
		{"open_app", `{"name":"Safari","command":"open"}`, ""},
		{"brightness", `{"action":"set","percent":0}`, `brightness {"action":"set","percent":0}`},
		{"brightness", `{"action":"set"}`, ""},
		{"brightness", `{"action":"get","percent":10}`, ""},
		{"volume", `{"action":"down"}`, `volume {"action":"down"}`},
		{"volume", `{"action":"set","percent":101}`, ""},
		{"volume", `{"action":"set","percent":1.5}`, ""},
		{"set_mute", `{"muted":false}`, `set_mute {"muted":false}`},
		{"set_mute", `{}`, ""},
		{"system_status", `{"item":"battery"}`, `system_status {"item":"battery"}`},
		{"system_status", `{"item":"unsupported"}`, ""},
		{"shell", `{}`, ""},
	}
	for _, tt := range cases {
		t.Run(tt.name+" "+tt.args, func(t *testing.T) {
			call := toolCall{Function: toolFunctionCall{tt.name, json.RawMessage(tt.args)}}
			got := execute(context.Background(), call, true)
			if tt.want == "" && got.err == nil {
				t.Fatal("expected tool call to be rejected")
			}
			if tt.want != "" && (got.text != tt.want || got.err != nil) {
				t.Fatalf("got %q (%v), want %q", got.text, got.err, tt.want)
			}
		})
	}
}

func TestRelativeLevel(t *testing.T) {
	step := 15
	cases := []struct {
		args    levelArgs
		current int
		want    int
	}{
		{levelArgs{Action: "up"}, 45, 55},
		{levelArgs{Action: "down", Percent: &step}, 45, 30},
		{levelArgs{Action: "up"}, 95, 100},
		{levelArgs{Action: "down", Percent: &step}, 5, 0},
	}
	for _, tt := range cases {
		if got := tt.args.target(tt.current); got != tt.want {
			t.Errorf("%s from %d: got %d, want %d", tt.args.Action, tt.current, got, tt.want)
		}
	}
}

func TestCheckAbsoluteLevel(t *testing.T) {
	cases := []struct {
		request string
		reply   string
		want    string
	}{
		{"set the volume to 35%", `{"percent":35}`, `{"action":"set","percent":35}`},
		{"set volume to 0%", `{"action":"set","percent":0}`, `{"action":"set","percent":0}`},
		{"set volume to 150%", `{"percent":100}`, ""},
		{"set volume to 35%", `{"percent":30}`, ""},
		{"set volume to 35%", `{"action":"down","percent":35}`, ""},
		{"turn the volume down by 35%", `{"action":"down","percent":35}`, `{"action":"down","percent":35}`},
	}
	for _, tt := range cases {
		call := toolCall{Function: toolFunctionCall{"volume", json.RawMessage(tt.reply)}}
		err := checkAbsoluteLevel(tt.request, &call)
		if tt.want == "" && err == nil {
			t.Errorf("%q with %s should have been rejected", tt.request, tt.reply)
		}
		if tt.want != "" && (string(call.Function.Arguments) != tt.want || err != nil) {
			t.Errorf("%q with %s: got %s (%v), want %s", tt.request, tt.reply, call.Function.Arguments, err, tt.want)
		}
	}
}
