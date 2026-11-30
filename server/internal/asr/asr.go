package asr

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"time"
)

type Options struct {
	BaseURL string // e.g. http://127.0.0.1:8080/v1 (local whisper.cpp/sherpa) or https://api.siliconflow.cn/v1
	APIKey  string
	Model   string // e.g. whisper-1 or FunAudioLLM/SenseVoiceSmall

	RealtimeURL    string // OpenAI Realtime transcription WebSocket endpoint
	RealtimeAPIKey string

	// Avoid a second upload competing with the final transcript on small devices.
	OnlyFirstUploadPreview bool
}

type Client struct {
	httpClient *http.Client
}

func NewClient() *Client {
	return &Client{httpClient: &http.Client{Timeout: 30 * time.Second}}
}

func (c *Client) Transcribe(ctx context.Context, opts Options, filename string, audio []byte) (string, error) {
	baseURL := strings.TrimRight(strings.TrimSpace(opts.BaseURL), "/")
	if baseURL == "" {
		return "", errors.New("尚未配置语音识别服务地址 (ASR_BASE_URL)，请在家长后台设置本地 whisper.cpp/sherpa 服务或兼容 OpenAI ASR 接口")
	}
	model := strings.TrimSpace(opts.Model)
	if model == "" {
		model = "whisper-1"
	}
	if filename == "" {
		filename = "audio.wav"
	}

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		return "", err
	}
	if _, err := part.Write(audio); err != nil {
		return "", err
	}
	_ = writer.WriteField("model", model)
	_ = writer.Close()

	endpoint := baseURL
	if !strings.HasSuffix(endpoint, "/audio/transcriptions") {
		endpoint += "/audio/transcriptions"
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, &body)
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	if strings.TrimSpace(opts.APIKey) != "" {
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(opts.APIKey))
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("ASR 请求失败: %w", err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("ASR HTTP %d: %s", resp.StatusCode, string(raw))
	}
	var res struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		return strings.TrimSpace(string(raw)), nil
	}
	return strings.TrimSpace(res.Text), nil
}
