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
const contextWindow = 4096

const systemPrompt = `You operate macOS for the user. Use tools for requests to open apps, change brightness or volume, or check battery. Use the app's full name. Mute and unmute affect audio output. Battery questions ask about system power. A question starting with "how do I" or "how can I" asks for instructions and needs no tool. Answer greetings and general questions directly, in plain text. If asked what you can do, say you can open apps, change screen brightness, control output volume and mute, and check battery. Ask a question if you need details. If the user requests multiple actions, call each tool in order. Only confirmed tool results establish what happened. When a request mentions two apps to open, call open_app once for each application. Say when a requested action is unavailable. Opening an app gives no access to its contents or buttons.`

const actionPrompt = `You operate macOS for the user. Use a tool for a single request to open an app, change brightness or volume, or check battery. Use the app's full name. Mute and unmute affect audio output. Battery questions ask about system power. A question starting with "how do I" or "how can I" asks for instructions and needs no tool. Unsupported requests need no tool.`

const textPrompt = `You are ToolCall, a local conversational assistant. Answer general knowledge questions directly and write code examples when asked. If a name is ambiguous, ask which meaning the user intends. Avoid guessing names or dates. You can explain how to do things in text. Your macOS tools can open apps, change brightness and volume, mute or unmute, and check the battery. Those are the only available system actions. Keep replies concise.`

type toolFunctionCall struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

type toolCall struct {
	ID       string           `json:"id,omitempty"`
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
	defineTool("open_app", "Open or activate an installed "+platformName()+" application by name.", properties{
		"name": properties{"type": "string", "description": "Full application name, e.g. " + exampleApp() + " or Google Chrome."},
	}, "name"),
	levelTool("brightness", "Read, set, increase, or decrease screen brightness."),
	levelTool("volume", "Read or adjust the output volume."),
	defineTool("set_mute", platformPrompt("Mute or unmute the Mac's audio output."), properties{
		"muted": properties{"type": "boolean"},
	}, "muted"),
	defineTool("system_status", platformPrompt("Read a current macOS setting or status. Select battery for charge, power source or remaining battery life; volume for audio level; brightness for display level."), properties{
		"item": properties{"type": "string", "enum": []string{"battery", "volume", "brightness"}},
	}, "item"),
}

type message struct {
	Role       string     `json:"role"`
	Content    string     `json:"content,omitempty"`
	ToolName   string     `json:"tool_name,omitempty"`
	ToolCalls  []toolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
}

type ollama struct {
	model   string
	url     string
	client  *http.Client
	think   bool
	session *modelSession
}

type generationStats struct {
	firstOutput  time.Duration
	firstReply   time.Duration
	elapsed      time.Duration
	load         time.Duration
	decode       time.Duration
	tokens       int
	promptTokens int
	priorTurns   int
	thinking     bool
}

func (s generationStats) meanTokenTime() time.Duration {
	if s.tokens <= 0 {
		return -1
	}
	return s.decode / time.Duration(s.tokens)
}

type generation struct {
	message
	stats generationStats
}

type chatChunk struct {
	Message struct {
		message
		Thinking string `json:"thinking"`
	} `json:"message"`
	Error        string        `json:"error"`
	Done         bool          `json:"done"`
	DoneReason   string        `json:"done_reason"`
	Load         time.Duration `json:"load_duration"`
	Decode       time.Duration `json:"eval_duration"`
	Tokens       int           `json:"eval_count"`
	PromptTokens int           `json:"prompt_eval_count"`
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

func (o ollama) chat(ctx context.Context, prompt string, history []message, available []tool) (generation, error) {
	var keepAlive string
	if o.session != nil {
		var err error
		keepAlive, err = o.session.begin(ctx, o)
		if err != nil {
			return generation{}, err
		}
		defer o.session.active.Done()
	}
	messages := append([]message{{Role: "system", Content: platformPrompt(prompt)}}, history...)
	tokenLimit := 256
	if o.think {
		tokenLimit = 1024
	}
	body, err := json.Marshal(struct {
		Model     string         `json:"model"`
		Messages  []message      `json:"messages"`
		Tools     []tool         `json:"tools,omitempty"`
		Stream    bool           `json:"stream"`
		Think     bool           `json:"think"`
		KeepAlive string         `json:"keep_alive,omitempty"`
		Options   map[string]any `json:"options"`
	}{
		Model: o.model, Messages: messages, Stream: true, Think: o.think, KeepAlive: keepAlive,
		Tools: available, Options: map[string]any{"temperature": 0, "num_predict": tokenLimit, "num_ctx": contextWindow},
	})
	if err != nil {
		return generation{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, o.url, bytes.NewReader(body))
	if err != nil {
		return generation{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	started := time.Now()
	response, err := o.client.Do(req)
	if err != nil {
		switch {
		case ctx.Err() != nil:
			return generation{}, ctx.Err()
		case errors.Is(err, context.DeadlineExceeded):
			return generation{}, errors.New("Ollama timed out. Try again once the model has loaded.")
		default:
			return generation{}, fmt.Errorf("cannot reach Ollama at 127.0.0.1:11434. Open the Ollama app or run ollama serve (%w)", err)
		}
	}
	defer response.Body.Close()

	decoder := json.NewDecoder(io.LimitReader(response.Body, 1<<20))
	if response.StatusCode != http.StatusOK {
		var reply chatChunk
		_ = decoder.Decode(&reply)
		switch {
		case response.StatusCode == http.StatusNotFound:
			return generation{}, fmt.Errorf("Ollama could not find %q. Run ollama pull %s", o.model, o.model)
		case reply.Error != "":
			return generation{}, fmt.Errorf("Ollama: %s", reply.Error)
		default:
			return generation{}, fmt.Errorf("Ollama returned HTTP %d", response.StatusCode)
		}
	}
	reply, err := readGeneration(decoder, started)
	if err != nil {
		return generation{}, err
	}
	reply.stats.thinking = o.think
	reply.Content = strings.TrimSpace(cleanText(reply.Content))
	if len(available) == 0 {
		reply.ToolCalls = nil
	} else if len(reply.ToolCalls) == 0 {
		// Qwen 0.6B sometimes puts a complete function object in the reply text.
		var call toolFunctionCall
		if err := decodeArgs(json.RawMessage(reply.Content), &call); err == nil && len(call.Arguments) != 0 {
			for _, definition := range available {
				if call.Name == definition.Function.Name {
					reply.ToolCalls = []toolCall{{Function: call}}
					reply.Content = ""
					break
				}
			}
		}
	}
	return reply, nil
}

func readGeneration(decoder *json.Decoder, started time.Time) (generation, error) {
	reply := generation{
		message: message{Role: "assistant"},
		// Zero is a valid measurement when a chunk arrives within one clock tick.
		stats: generationStats{firstOutput: -1, firstReply: -1},
	}
	var content strings.Builder
	callsByID := make(map[string]int)
	for {
		var chunk chatChunk
		if err := decoder.Decode(&chunk); err != nil {
			if err == io.EOF {
				return generation{}, errors.New("Ollama closed the stream before completing the reply")
			}
			return generation{}, fmt.Errorf("read Ollama stream: %w", err)
		}
		if chunk.Error != "" {
			return generation{}, fmt.Errorf("Ollama: %s", chunk.Error)
		}
		elapsed := time.Since(started)
		output := chunk.Message.Content != "" || len(chunk.Message.ToolCalls) > 0
		if reply.stats.firstOutput < 0 && (output || chunk.Message.Thinking != "") {
			reply.stats.firstOutput = elapsed
		}
		if reply.stats.firstReply < 0 && output {
			reply.stats.firstReply = elapsed
		}
		content.WriteString(chunk.Message.Content)
		for _, call := range chunk.Message.ToolCalls {
			if index, exists := callsByID[call.ID]; exists {
				reply.ToolCalls[index] = call
				continue
			}
			if call.ID != "" {
				callsByID[call.ID] = len(reply.ToolCalls)
			}
			reply.ToolCalls = append(reply.ToolCalls, call)
		}
		if chunk.Done {
			if chunk.DoneReason == "length" && len(reply.ToolCalls) > 0 {
				return generation{}, errors.New("Ollama hit its output limit while generating tool calls")
			}
			reply.Content = content.String()
			reply.stats.elapsed = elapsed
			reply.stats.load, reply.stats.decode, reply.stats.tokens = chunk.Load, chunk.Decode, chunk.Tokens
			reply.stats.promptTokens = chunk.PromptTokens
			return reply, nil
		}
	}
}
