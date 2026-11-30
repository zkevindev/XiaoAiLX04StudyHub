package asr

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/xiaoailx04/studyhub/internal/audio"
)

const (
	streamSampleRate   = 16000
	pcmBytesPerSecond  = 2 * streamSampleRate
	maxStreamPCMBytes  = 60 * pcmBytesPerSecond
	firstPreviewBytes  = 8 * pcmBytesPerSecond / 10
	nextPreviewBytes   = 12 * pcmBytesPerSecond / 10
	maxPreviewBytes    = 6 * pcmBytesPerSecond
	maxPreviewRequests = 3
)

var errInvalidStreamPCM = errors.New("语音识别音频不是有效的 16 kHz 单声道 PCM")

// TranscribeStream consumes 16 kHz mono PCM16 little-endian until input closes.
// onPartial receives cumulative provisional text. The return value contains the
// authoritative final transcript. Cancel ctx to discard an unfinished turn.
func (c *Client) TranscribeStream(ctx context.Context, opts Options, input <-chan []byte, onPartial func(string) error) (string, error) {
	if strings.TrimSpace(opts.RealtimeURL) != "" {
		return transcribeRealtime(ctx, opts, input, onPartial)
	}
	return c.transcribeUploads(ctx, opts, input, onPartial)
}

func (c *Client) transcribeUploads(ctx context.Context, opts Options, input <-chan []byte, onPartial func(string) error) (string, error) {
	if strings.TrimSpace(opts.BaseURL) == "" {
		return "", errors.New("尚未配置语音识别服务地址 (ASR_BASE_URL)")
	}

	previewCtx, stopPreview := context.WithCancel(ctx)
	defer stopPreview()
	previewResult := make(chan string, 1)
	var pcm []byte
	var previewInFlight bool
	var previews int
	var lastText string
	nextPreview := firstPreviewBytes
	previewLimit := maxPreviewRequests
	if opts.OnlyFirstUploadPreview {
		previewLimit = 1
	}

	for {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case text := <-previewResult:
			previewInFlight = false
			if text != "" && text != lastText && ctx.Err() == nil {
				lastText = text
				if err := onPartial(text); err != nil {
					return "", err
				}
			}
		case frame, ok := <-input:
			if err := ctx.Err(); err != nil {
				return "", err
			}
			if !ok {
				stopPreview()
				if len(pcm) == 0 {
					return "", nil
				}
				return c.Transcribe(ctx, opts, "speech.wav", WAVFromPCM16(pcm))
			}
			if len(frame)%2 != 0 || len(frame) > maxStreamPCMBytes-len(pcm) {
				return "", errInvalidStreamPCM
			}
			pcm = append(pcm, frame...)
			if onPartial == nil || previewInFlight || previews >= previewLimit || len(pcm) < nextPreview || len(pcm) > maxPreviewBytes {
				continue
			}
			previewInFlight = true
			previews++
			nextPreview = len(pcm) + nextPreviewBytes
			snapshot := WAVFromPCM16(pcm)
			go func() {
				// Upload-only engines re-decode this prefix. Keep a single preview
				// request in flight and prioritize the final when the turn ends.
				requestCtx, cancel := context.WithTimeout(previewCtx, 1500*time.Millisecond)
				defer cancel()
				text, err := c.Transcribe(requestCtx, opts, "speech.wav", snapshot)
				if err != nil {
					text = ""
				}
				previewResult <- text
			}()
		}
	}
}

// WAVFromPCM16 wraps 16 kHz mono little-endian PCM in a WAV container.
func WAVFromPCM16(pcm []byte) []byte {
	header := audio.MonoPCM16WAVHeader(streamSampleRate, uint32(len(pcm)))
	return append(header[:], pcm...)
}
