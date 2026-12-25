package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const ollamaURL = "http://127.0.0.1:11434/api/chat"

const systemPrompt = `You operate macOS for the user. Use tools for requests to open apps, change brightness or volume, or check battery. Use the app's full name. Mute and unmute affect audio output. Battery questions ask about system power. A question starting with "how do I" or "how can I" asks for instructions and needs no tool. Answer greetings and general questions directly, in plain text. If asked what you can do, say you can open apps, change screen brightness, control output volume and mute, and check battery. Ask a question if you need details. If the user requests multiple actions, call each tool in order. Only confirmed tool results establish what happened. When a request mentions two apps to open, call open_app once for each application.`

const actionPrompt = `You operate macOS for the user. Use a tool for a single request to open an app, change brightness or volume, or check battery. Use the app's full name. Mute and unmute affect audio output. Battery questions ask about system power. A question starting with "how do I" or "how can I" asks for instructions and needs no tool. Unsupported requests need no tool.`

type toolFunctionCall struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

type toolCall struct {
	Function toolFunctionCall `json:"function"`
}

type properties map[string]any

type tool struct {
	Type     string       `json:"type"`
	Function toolFunction `json:"function"`
}

type toolFunction struct {
	Name        string     `json:"name"`
	Description string     `json:"description"`
	Parameters  parameters `json:"parameters"`
}

type parameters struct {
	Type                 string     `json:"type"`
	Properties           properties `json:"properties"`
	Required             []string   `json:"required,omitempty"`
	AdditionalProperties bool       `json:"additionalProperties"`
}

func defineTool(name, description string, fields properties, required ...string) tool {
	return tool{"function", toolFunction{name, description, parameters{
		Type: "object", Properties: fields, Required: required,
	}}}
}

func levelTool(name, description string) tool {
	return defineTool(name, description, properties{
		"action": properties{"type": "string", "enum": []string{"get", "set", "up", "down"}},
		"percent": properties{
			"type":        "integer",
			"description": "Percent for set; step in percentage points for up/down. Omit for other actions.",
		},
	}, "action")
}

var tools = []tool{
	defineTool("open_app", "Open or activate an installed macOS application by name.", properties{
		"name": properties{"type": "string", "description": "Full application name, e.g. Safari or Google Chrome."},
	}, "name"),
	levelTool("brightness", "Read, set, increase, or decrease screen brightness."),
	levelTool("volume", "Read or adjust the output volume."),
	defineTool("set_mute", "Mute or unmute the Mac's audio output.", properties{
		"muted": properties{"type": "boolean"},
	}, "muted"),
	defineTool("system_status", "Read a current macOS setting or status. Select battery for charge, power source or remaining battery life; volume for audio level; brightness for display level.", properties{
		"item": properties{"type": "string", "enum": []string{"battery", "volume", "brightness"}},
	}, "item"),
}

type message struct {
	Role      string     `json:"role"`
	Content   string     `json:"content,omitempty"`
	ToolName  string     `json:"tool_name,omitempty"`
	ToolCalls []toolCall `json:"tool_calls,omitempty"`
}

type ollama struct {
	model  string
	url    string
	client *http.Client
}

func newOllama(model string) ollama {
	return ollama{
		model: model, url: ollamaURL,
		client: &http.Client{
			Timeout: 90 * time.Second,
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

func (o ollama) chat(ctx context.Context, prompt string, history []message, available []tool) (message, error) {
	messages := append([]message{{Role: "system", Content: prompt}}, history...)
	body, err := json.Marshal(struct {
		Model    string         `json:"model"`
		Messages []message      `json:"messages"`
		Tools    []tool         `json:"tools,omitempty"`
		Stream   bool           `json:"stream"`
		Think    bool           `json:"think"`
		Options  map[string]any `json:"options"`
	}{
		Model: o.model, Messages: messages,
		Tools: available, Options: map[string]any{"temperature": 0, "num_predict": 256},
	})
	if err != nil {
		return message{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, o.url, bytes.NewReader(body))
	if err != nil {
		return message{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	response, err := o.client.Do(req)
	if err != nil {
		switch {
		case ctx.Err() != nil:
			return message{}, ctx.Err()
		case errors.Is(err, context.DeadlineExceeded):
			return message{}, errors.New("Ollama timed out. Try again once the model has loaded.")
		default:
			return message{}, fmt.Errorf("cannot reach Ollama at 127.0.0.1:11434. Open the Ollama app or run ollama serve (%w)", err)
		}
	}
	defer response.Body.Close()

	var reply struct {
		Message message `json:"message"`
		Error   string  `json:"error"`
	}
	err = json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&reply)
	if response.StatusCode != http.StatusOK {
		switch {
		case response.StatusCode == http.StatusNotFound:
			return message{}, fmt.Errorf("Ollama could not find %q. Run ollama pull %s", o.model, o.model)
		case reply.Error != "":
			return message{}, fmt.Errorf("Ollama: %s", reply.Error)
		default:
			return message{}, fmt.Errorf("Ollama returned HTTP %d", response.StatusCode)
		}
	}
	if err != nil {
		return message{}, fmt.Errorf("read Ollama response: %w", err)
	}
	if reply.Error != "" {
		return message{}, fmt.Errorf("Ollama: %s", reply.Error)
	}
	msg := reply.Message
	msg.Role = "assistant"
	msg.Content = strings.TrimSpace(cleanText(msg.Content))
	if len(available) == 0 {
		msg.ToolCalls = nil
	} else if len(msg.ToolCalls) == 0 {
		// Qwen 0.6B sometimes puts a complete function object in the reply text.
		var call toolFunctionCall
		if err := decodeArgs(json.RawMessage(msg.Content), &call); err == nil && len(call.Arguments) != 0 {
			for _, definition := range available {
				if call.Name == definition.Function.Name {
					msg.ToolCalls = []toolCall{{Function: call}}
					msg.Content = ""
					break
				}
			}
		}
	}
	return msg, nil
}
