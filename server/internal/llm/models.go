package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"
)

type ModelInfo struct {
	ID              string   `json:"id"`
	Name            string   `json:"name,omitempty"`
	OwnedBy         string   `json:"owned_by,omitempty"`
	ContextWindow   int64    `json:"context_window,omitempty"`
	MaxOutputTokens int64    `json:"max_output_tokens,omitempty"`
	InputModalities []string `json:"input_modalities,omitempty"`
}

func (c *Client) ListModels(ctx context.Context, opts Options) ([]string, error) {
	catalog, err := c.ListModelCatalog(ctx, opts)
	if err != nil {
		return nil, err
	}
	models := make([]string, 0, len(catalog))
	for _, item := range catalog {
		models = append(models, item.ID)
	}
	return models, nil
}

func (c *Client) ListModelCatalog(ctx context.Context, opts Options) ([]ModelInfo, error) {
	if strings.TrimSpace(opts.APIKey) == "" {
		return nil, errors.New("请先填写 API Key")
	}
	baseURL := strings.TrimRight(strings.TrimSpace(opts.BaseURL), "/")
	if baseURL == "" {
		return nil, errors.New("请先填写 OpenAI 兼容接口地址")
	}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/models", nil)
	if err != nil {
		return nil, errors.New("模型接口地址无效")
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(opts.APIKey))
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, errors.New("无法连接模型服务，请检查地址、网络和密钥")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("模型服务返回 HTTP %d，请检查地址、密钥和权限", resp.StatusCode)
	}
	var payload struct {
		Data []struct {
			ID              json.RawMessage `json:"id"`
			Name            string          `json:"name"`
			OwnedBy         string          `json:"owned_by"`
			ContextWindow   int64           `json:"context_window"`
			MaxOutputTokens int64           `json:"max_output_tokens"`
			InputModalities []string        `json:"input_modalities"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&payload); err != nil {
		return nil, errors.New("模型列表响应不是有效的 OpenAI 兼容格式")
	}
	seen := make(map[string]bool)
	models := make([]ModelInfo, 0, len(payload.Data))
	for _, item := range payload.Data {
		var id string
		if json.Unmarshal(item.ID, &id) != nil {
			continue
		}
		id = strings.TrimSpace(id)
		if id == "" || len(id) > 200 || strings.ContainsAny(id, "\r\n\x00") || seen[id] {
			continue
		}
		seen[id] = true
		models = append(models, ModelInfo{ID: id, Name: strings.TrimSpace(item.Name), OwnedBy: strings.TrimSpace(item.OwnedBy), ContextWindow: item.ContextWindow, MaxOutputTokens: item.MaxOutputTokens, InputModalities: item.InputModalities})
	}
	if len(models) == 0 {
		return nil, errors.New("模型服务返回了空模型列表")
	}
	sort.Slice(models, func(i, j int) bool { return models[i].ID < models[j].ID })
	return models, nil
}
