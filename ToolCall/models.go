package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
)

type localModel struct {
	Name     string
	Size     int64
	Thinking bool
}

func isCloudModel(name string) bool {
	name = strings.ToLower(name)
	return strings.HasSuffix(name, ":cloud") || strings.HasSuffix(name, "-cloud")
}

func (o ollama) localToolModels(ctx context.Context) ([]localModel, int, error) {
	var catalog struct {
		Models []struct {
			Name        string `json:"name"`
			Model       string `json:"model"`
			Size        int64  `json:"size"`
			RemoteHost  string `json:"remote_host"`
			RemoteModel string `json:"remote_model"`
		} `json:"models"`
	}
	if err := o.modelMetadata(ctx, http.MethodGet, "/api/tags", nil, &catalog); err != nil {
		return nil, 0, err
	}

	var models []localModel
	unavailable := 0
	for _, entry := range catalog.Models {
		name := entry.Name
		if name == "" {
			name = entry.Model
		}
		if name == "" || isCloudModel(name) || entry.RemoteHost != "" || entry.RemoteModel != "" {
			continue
		}
		body, err := json.Marshal(map[string]string{"model": name})
		if err != nil {
			return nil, 0, err
		}
		var details struct {
			Capabilities []string `json:"capabilities"`
			RemoteHost   string   `json:"remote_host"`
			RemoteModel  string   `json:"remote_model"`
		}
		if err := o.modelMetadata(ctx, http.MethodPost, "/api/show", body, &details); err != nil {
			unavailable++
			continue
		}
		if slices.Contains(details.Capabilities, "tools") && details.RemoteHost == "" && details.RemoteModel == "" {
			models = append(models, localModel{
				Name: name, Size: entry.Size, Thinking: slices.Contains(details.Capabilities, "thinking"),
			})
		}
	}
	slices.SortFunc(models, func(a, b localModel) int { return strings.Compare(a.Name, b.Name) })
	return models, unavailable, nil
}

func (o ollama) modelMetadata(ctx context.Context, method, path string, body []byte, out any) error {
	url := strings.TrimSuffix(o.url, "/api/chat") + path
	req, err := http.NewRequestWithContext(ctx, method, url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := o.client.Do(req)
	if err != nil {
		return fmt.Errorf("could not read Ollama models: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("Ollama returned HTTP %d for %s", resp.StatusCode, path)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(out); err != nil {
		return fmt.Errorf("read Ollama model metadata: %w", err)
	}
	return nil
}
