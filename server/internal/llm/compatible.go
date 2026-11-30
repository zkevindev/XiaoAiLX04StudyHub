package llm

import (
	"bufio"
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

// Usage is deliberately limited to metadata; no child text or credential enters
// the accounting pipeline. TokensKnown distinguishes missing usage from zero.
type Usage struct {
	ProfileID        int64
	Provider         string
	Model            string
	Purpose          string
	Status           string
	HTTPStatus       int
	DurationMS       int64
	TokensKnown      bool
	PromptTokens     int64
	CompletionTokens int64
	TotalTokens      int64
	CachedTokens     int64
	StartedAt        time.Time
}

type responseUsage struct {
	PromptTokens         *int64 `json:"prompt_tokens"`
	CompletionTokens     *int64 `json:"completion_tokens"`
	TotalTokens          *int64 `json:"total_tokens"`
	PromptCacheHitTokens *int64 `json:"prompt_cache_hit_tokens"`
	CachedTokens         *int64 `json:"cached_tokens"`
	InputTokensDetails   struct {
		CachedTokens *int64 `json:"cached_tokens"`
	} `json:"input_tokens_details"`
	PromptTokensDetails struct {
		CachedTokens *int64 `json:"cached_tokens"`
	} `json:"prompt_tokens_details"`
}

func (u *Usage) setTokens(r *responseUsage) {
	if r == nil {
		return
	}
	valid := func(p *int64) bool { return p != nil && *p >= 0 && *p <= 1_000_000_000_000 }
	if valid(r.PromptTokens) {
		u.PromptTokens = *r.PromptTokens
	}
	if valid(r.CompletionTokens) {
		u.CompletionTokens = *r.CompletionTokens
	}
	u.TokensKnown = valid(r.PromptTokens) && valid(r.CompletionTokens)
	if valid(r.TotalTokens) {
		u.TotalTokens = *r.TotalTokens
	} else {
		u.TotalTokens = u.PromptTokens + u.CompletionTokens
	}
	if valid(r.PromptTokensDetails.CachedTokens) {
		u.CachedTokens = *r.PromptTokensDetails.CachedTokens
	} else if valid(r.PromptCacheHitTokens) {
		u.CachedTokens = *r.PromptCacheHitTokens
	} else if valid(r.CachedTokens) {
		u.CachedTokens = *r.CachedTokens
	} else if valid(r.InputTokensDetails.CachedTokens) {
		u.CachedTokens = *r.InputTokensDetails.CachedTokens
	}
	if u.CachedTokens > u.PromptTokens {
		u.CachedTokens = u.PromptTokens
	}
}

func withDefaultPurpose(o Options, purpose string) Options {
	if o.Purpose == "" {
		o.Purpose = purpose
	}
	return o
}

func (c *Client) callChat(ctx context.Context, opts Options, msgs []chatMessage, temp float64, maxTokens int) (string, error) {
	return c.callChatRaw(ctx, opts, msgs, temp, maxTokens)
}

func (c *Client) callChatRaw(ctx context.Context, opts Options, msgs any, temp float64, maxTokens int) (answer string, retErr error) {
	if strings.TrimSpace(opts.APIKey) == "" {
		return "", errors.New("尚未配置模型 API Key，请先在家长后台的模型与用量页面配置")
	}
	baseURL := strings.TrimRight(strings.TrimSpace(opts.BaseURL), "/")
	if baseURL == "" {
		baseURL = "https://api.deepseek.com/v1"
	}
	model := strings.TrimSpace(opts.Model)
	if model == "" {
		model = "deepseek-chat"
	}
	connectionTest := opts.Purpose == "connection_test"
	payload := map[string]any{"model": model, "messages": msgs, "temperature": temp, "max_tokens": maxTokens}
	stream, includeUsage, retryWithoutStream := false, false, false
	if opts.OnText != nil {
		switch opts.Provider {
		case "", "openai", "deepseek", "qwen":
			stream, includeUsage = true, true
		case "kimi", "doubao", "zhipu", "siliconflow", "custom":
			stream = opts.StreamCompatible
			retryWithoutStream = stream
			// Zhipu sends final usage by default. SiliconFlow and custom
			// gateways can return usage without this optional setting.
			includeUsage = stream && (opts.Provider == "kimi" || opts.Provider == "doubao")
		}
	}
	if stream {
		payload["stream"] = true
		if includeUsage {
			payload["stream_options"] = map[string]bool{"include_usage": true}
		}
	}
	// The newer OpenAI reasoning family rejects temperature and max_tokens.
	lowModel := strings.ToLower(model)
	if opts.Provider == "openai" && (strings.HasPrefix(lowModel, "o1") || strings.HasPrefix(lowModel, "o3") || strings.HasPrefix(lowModel, "o4") || strings.HasPrefix(lowModel, "gpt-5")) {
		delete(payload, "temperature")
		delete(payload, "max_tokens")
		payload["max_completion_tokens"] = maxTokens
	}
	// Qwen thinking models need thinking disabled for ordinary non-streaming chat.
	if opts.Provider == "qwen" {
		payload["enable_thinking"] = false
	}
	// Kimi K2.6 instant mode works with plain-text history; its temperature is
	// fixed by the provider and must not inherit our per-feature sampling values.
	if opts.Provider == "kimi" && lowModel == "kimi-k2.6" {
		payload["thinking"] = map[string]string{"type": "disabled"}
		delete(payload, "temperature")
	}
	// Official DeepSeek V4 can spend the entire probe token budget on reasoning.
	if opts.Provider == "deepseek" && connectionTest &&
		(lowModel == "deepseek-flash" || lowModel == "deepseek-v4-pro") {
		switch baseURL {
		case "https://api.deepseek.com", "https://api.deepseek.com/v1", "https://api.deepseek.com/beta":
			payload["thinking"] = map[string]string{"type": "disabled"}
		}
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return "", errors.New("构造模型请求失败")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", errors.New("模型接口地址无效，请检查 Base URL")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(opts.APIKey))
	if err := ctx.Err(); err != nil {
		return "", err
	}
	u := Usage{ProfileID: opts.ProfileID, Provider: opts.Provider, Model: model, Purpose: opts.Purpose, Status: "error", StartedAt: time.Now()}
	if u.Provider == "" {
		u.Provider = "deepseek"
	}
	if u.Purpose == "" {
		u.Purpose = "chat"
	}
	// Starts immediately before Do: validation failures never inflate call counts.
	defer func() {
		u.DurationMS = time.Since(u.StartedAt).Milliseconds()
		if retErr == nil {
			u.Status = "success"
		} else if errors.Is(ctx.Err(), context.Canceled) {
			u.Status = "cancelled"
		}
		if opts.OnUsage != nil {
			opts.OnUsage(u)
		}
	}()
	resp, err := c.httpClient.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", errors.New("连接模型服务失败，请检查网络或接口地址")
	}
	defer resp.Body.Close()
	u.HTTPStatus = resp.StatusCode
	contentType := strings.TrimSpace(strings.SplitN(resp.Header.Get("Content-Type"), ";", 2)[0])
	if stream && resp.StatusCode >= 200 && resp.StatusCode < 300 && strings.EqualFold(contentType, "text/event-stream") {
		return readChatStream(ctx, resp.Body, &u, opts)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, (1<<20)+1))
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", errors.New("读取模型响应失败")
	}
	if len(raw) > 1<<20 {
		return "", errors.New("模型响应过大")
	}
	var parsed struct {
		Model   string `json:"model"`
		Choices []struct {
			Message *chatMessage   `json:"message"`
			Usage   *responseUsage `json:"usage"`
		} `json:"choices"`
		Usage *responseUsage  `json:"usage"`
		Error json.RawMessage `json:"error"`
	}
	if err = json.Unmarshal(raw, &parsed); err != nil {
		return "", fmt.Errorf("模型返回了无法解析的响应（HTTP %d）", resp.StatusCode)
	}
	if retryWithoutStream && len(parsed.Choices) == 0 && parsed.Usage == nil &&
		rejectedStreamParameter(resp.StatusCode, parsed.Error) {
		fallback := opts
		fallback.StreamCompatible = false
		// The server explicitly rejected the request parameter before returning
		// any model output or usage. Record only the non-streaming attempt.
		opts.OnUsage = nil
		_ = resp.Body.Close()
		return c.callChatRaw(ctx, fallback, msgs, temp, maxTokens)
	}
	if len(parsed.Choices) > 0 && parsed.Choices[0].Usage != nil {
		choiceUsage := parsed.Choices[0].Usage
		if parsed.Usage == nil {
			parsed.Usage = choiceUsage
		} else if parsed.Usage.CachedTokens == nil && parsed.Usage.PromptCacheHitTokens == nil && parsed.Usage.PromptTokensDetails.CachedTokens == nil && parsed.Usage.InputTokensDetails.CachedTokens == nil {
			parsed.Usage.CachedTokens = choiceUsage.CachedTokens
		}
	}
	u.setTokens(parsed.Usage)
	if actual := strings.TrimSpace(parsed.Model); actual != "" && len(actual) <= 200 && !strings.Contains(actual, opts.APIKey) {
		u.Model = actual
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 || (connectionTest && resp.StatusCode != http.StatusOK) {
		return "", modelHTTPError(resp.StatusCode)
	}
	if len(parsed.Error) > 0 && string(parsed.Error) != "null" {
		return "", errors.New("模型服务返回错误，请检查模型名称或在平台控制台查看状态")
	}
	if len(parsed.Choices) > 0 && parsed.Choices[0].Message != nil {
		content := strings.TrimSpace(parsed.Choices[0].Message.Content)
		if content != "" || connectionTest {
			return content, nil
		}
	}
	return "", errors.New("模型未返回可用内容，请检查模型类型或重试")
}

func rejectedStreamParameter(status int, raw json.RawMessage) bool {
	if status != http.StatusBadRequest && status != http.StatusUnprocessableEntity {
		return false
	}
	var detail struct {
		Code  string `json:"code"`
		Param string `json:"param"`
	}
	if json.Unmarshal(raw, &detail) != nil || detail.Param != "stream" {
		return false
	}
	switch detail.Code {
	case "unsupported_parameter", "unsupported_value", "invalid_parameter", "not_supported":
		return true
	default:
		return false
	}
}

func readChatStream(ctx context.Context, body io.Reader, usage *Usage, opts Options) (string, error) {
	limited := &io.LimitedReader{R: body, N: (1 << 20) + 1}
	scanner := bufio.NewScanner(limited)
	scanner.Buffer(make([]byte, 4096), 256*1024)
	var answer strings.Builder
	finished := false
	for scanner.Scan() {
		data, isData := strings.CutPrefix(scanner.Text(), "data:")
		if !isData {
			continue
		}
		data = strings.TrimSpace(data)
		if data == "[DONE]" {
			finished = true
			break
		}
		var chunk struct {
			Model   string `json:"model"`
			Choices []struct {
				Delta  chatMessage `json:"delta"`
				Finish string      `json:"finish_reason"`
			} `json:"choices"`
			Usage *responseUsage  `json:"usage"`
			Error json.RawMessage `json:"error"`
		}
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			return "", errors.New("模型返回了无法解析的流式响应")
		}
		if len(chunk.Error) > 0 && string(chunk.Error) != "null" {
			return "", errors.New("模型服务返回错误，请在平台控制台查看状态")
		}
		usage.setTokens(chunk.Usage)
		if actual := strings.TrimSpace(chunk.Model); actual != "" && len(actual) <= 200 && !strings.Contains(actual, opts.APIKey) {
			usage.Model = actual
		}
		if len(chunk.Choices) == 0 {
			continue
		}
		choice := chunk.Choices[0]
		finished = finished || choice.Finish != ""
		if choice.Delta.Content != "" {
			answer.WriteString(choice.Delta.Content)
			if err := opts.OnText(answer.String()); err != nil {
				return "", err
			}
		}
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if scanner.Err() != nil || limited.N <= 0 || !finished {
		return "", errors.New("模型流式响应未完整结束")
	}
	result := strings.TrimSpace(answer.String())
	if result == "" {
		return "", errors.New("模型未返回可用内容，请检查模型类型或重试")
	}
	return result, nil
}
func modelHTTPError(code int) error {
	switch code {
	case 401, 403:
		return fmt.Errorf("模型授权失败（HTTP %d），请检查 API Key 和模型权限", code)
	case 402:
		return errors.New("模型账户额度不足（HTTP 402），请到平台控制台检查余额")
	case 429:
		return errors.New("模型请求受限（HTTP 429），请稍后重试或查看平台额度")
	case 404:
		return errors.New("模型或接口不存在（HTTP 404），请检查 Base URL 与模型名称")
	}
	return fmt.Errorf("模型调用失败（HTTP %d），请稍后重试或检查平台控制台", code)
}

// TestConnection uses a fixed synthetic prompt and still counts its real usage.
func (c *Client) TestConnection(ctx context.Context, opts Options) (string, error) {
	opts.Purpose = "connection_test"
	maxTokens := 32
	model := strings.ToLower(opts.Model)
	if opts.Provider == "openai" && (strings.HasPrefix(model, "o1") || strings.HasPrefix(model, "o3") || strings.HasPrefix(model, "o4") || strings.HasPrefix(model, "gpt-5")) {
		maxTokens = 256
	}
	return c.callChat(ctx, opts, []chatMessage{{Role: "user", Content: "请只回复：连接成功"}}, 0.1, maxTokens)
}
