package asr

import (
	"context"
	"encoding/binary"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

const openAILiveTranscribeModel = "gpt-live-transcribe"

var (
	errNoRealtimeAudio = errors.New("no realtime ASR audio")
	errRealtimeClosed  = errors.New("实时语音识别连接已中断")
)

// ValidRealtimeURL reports whether the specified endpoint can start a
// transcription-only session over an encrypted or loopback WebSocket.
func ValidRealtimeURL(endpoint string) bool {
	_, err := realtimeEndpoint(endpoint)
	return err == nil
}

func realtimeEndpoint(endpoint string) (string, error) {
	invalid := errors.New("无效的实时语音识别 WebSocket 地址")
	parsed, err := url.Parse(strings.TrimSpace(endpoint))
	if err != nil || parsed.Hostname() == "" || parsed.User != nil || parsed.Fragment != "" {
		return "", invalid
	}
	if parsed.Scheme != "wss" {
		host := parsed.Hostname()
		ip := net.ParseIP(host)
		if parsed.Scheme != "ws" || !(strings.EqualFold(host, "localhost") || ip.IsLoopback()) {
			return "", invalid
		}
	}
	query, err := url.ParseQuery(parsed.RawQuery)
	if err != nil || len(query) > 1 || (len(query) == 1 && !query.Has("intent")) {
		return "", invalid
	}
	if intent, ok := query["intent"]; ok && (len(intent) != 1 || intent[0] != "transcription") {
		return "", invalid
	}
	query.Set("intent", "transcription")
	parsed.RawQuery = query.Encode()
	return parsed.String(), nil
}

type realtimeEvent struct {
	Type       string `json:"type"`
	ItemID     string `json:"item_id"`
	Delta      string `json:"delta"`
	Transcript string `json:"transcript"`
}

func transcribeRealtime(parent context.Context, opts Options, input <-chan []byte, onPartial func(string) error) (string, error) {
	endpoint, err := realtimeEndpoint(opts.RealtimeURL)
	if err != nil {
		return "", err
	}
	key := strings.TrimSpace(opts.RealtimeAPIKey)
	if key == "" {
		return "", errors.New("尚未配置实时语音识别密钥 (ASR_REALTIME_API_KEY)")
	}
	ctx, cancel := context.WithTimeout(parent, 75*time.Second)
	defer cancel()
	dialer := *websocket.DefaultDialer
	dialer.HandshakeTimeout = 5 * time.Second
	conn, _, err := dialer.DialContext(ctx, endpoint, http.Header{"Authorization": {"Bearer " + key}})
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", errors.New("无法连接实时语音识别服务")
	}
	defer conn.Close()
	stopClose := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stopClose()
	conn.SetReadLimit(256 * 1024)

	if err := configureRealtimeASR(conn); err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", err
	}
	deadline, _ := ctx.Deadline()
	_ = conn.SetReadDeadline(deadline)

	sent := make(chan error, 1)
	writerDone := make(chan struct{})
	go func() {
		defer close(writerDone)
		err := sendRealtimeAudio(ctx, conn, input)
		sent <- err
		if err != nil {
			_ = conn.Close()
		}
	}()
	defer func() {
		cancel()
		_ = conn.Close()
		<-writerDone
	}()

	result, err := readRealtimeTranscript(ctx, conn, onPartial)
	if err != errRealtimeClosed {
		return result, err
	}
	// The writer closes the socket to unblock reads when input is invalid or
	// empty. Prefer that outcome to the resulting transport error.
	select {
	case sendErr := <-sent:
		switch sendErr {
		case errNoRealtimeAudio:
			return "", nil
		case nil:
		default:
			return "", sendErr
		}
	default:
	}
	return "", err
}

func configureRealtimeASR(conn *websocket.Conn) error {
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	update := map[string]any{
		"type": "session.update",
		"session": map[string]any{
			"type": "transcription",
			"audio": map[string]any{
				"input": map[string]any{
					"format":         map[string]any{"type": "audio/pcm", "rate": 24000},
					"transcription":  map[string]string{"model": openAILiveTranscribeModel, "delay": "low"},
					"turn_detection": nil,
				},
			},
		},
	}
	if err := writeRealtimeASR(conn, update); err != nil {
		return err
	}
	for {
		var event realtimeEvent
		if err := conn.ReadJSON(&event); err != nil {
			return errors.New("实时语音识别服务未完成会话初始化")
		}
		switch event.Type {
		case "session.updated":
			return nil
		case "error":
			return errors.New("实时语音识别服务拒绝会话配置")
		}
	}
}

func writeRealtimeASR(conn *websocket.Conn, event any) error {
	_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	if err := conn.WriteJSON(event); err != nil {
		return errRealtimeClosed
	}
	return nil
}

func sendRealtimeAudio(ctx context.Context, conn *websocket.Conn, input <-chan []byte) error {
	var resample pcm16To24
	var bytesRead int
	appendAudio := func(audio []byte) error {
		return writeRealtimeASR(conn, struct {
			Type  string `json:"type"`
			Audio []byte `json:"audio"`
		}{Type: "input_audio_buffer.append", Audio: audio})
	}
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case frame, ok := <-input:
			if err := ctx.Err(); err != nil {
				return err
			}
			if !ok {
				if bytesRead == 0 {
					return errNoRealtimeAudio
				}
				if err := appendAudio(binary.LittleEndian.AppendUint16(nil, uint16(resample.previous))); err != nil {
					return err
				}
				return writeRealtimeASR(conn, map[string]string{"type": "input_audio_buffer.commit"})
			}
			if len(frame)%2 != 0 || len(frame) > maxStreamPCMBytes-bytesRead {
				return errInvalidStreamPCM
			}
			if len(frame) == 0 {
				continue
			}
			bytesRead += len(frame)
			if err := appendAudio(resample.convert(frame)); err != nil {
				return err
			}
		}
	}
}

func readRealtimeTranscript(ctx context.Context, conn *websocket.Conn, onPartial func(string) error) (string, error) {
	var draftItem, committedItem, lastCaption string
	var draft strings.Builder
	for {
		var event realtimeEvent
		if err := conn.ReadJSON(&event); err != nil {
			if ctx.Err() != nil {
				return "", ctx.Err()
			}
			return "", errRealtimeClosed
		}
		if err := ctx.Err(); err != nil {
			return "", err
		}
		switch event.Type {
		case "input_audio_buffer.committed":
			if event.ItemID == "" || committedItem != "" {
				continue
			}
			committedItem = event.ItemID
			if draftItem != "" && draftItem != committedItem {
				draft.Reset()
				lastCaption = ""
			}
			draftItem = committedItem
		case "conversation.item.input_audio_transcription.delta":
			if onPartial == nil || event.ItemID == "" || event.Delta == "" {
				continue
			}
			if draftItem == "" {
				draftItem = event.ItemID
			}
			if event.ItemID != draftItem {
				continue
			}
			if draft.Len()+len(event.Delta) > 16*1024 {
				return "", errors.New("实时语音识别返回的转写过长")
			}
			draft.WriteString(event.Delta)
			if caption := strings.TrimSpace(draft.String()); caption != lastCaption {
				lastCaption = caption
				if err := onPartial(caption); err != nil {
					return "", err
				}
			}
		case "conversation.item.input_audio_transcription.completed":
			if committedItem != "" && event.ItemID == committedItem {
				return strings.TrimSpace(event.Transcript), nil
			}
		case "conversation.item.input_audio_transcription.failed":
			if event.ItemID == draftItem || event.ItemID == committedItem {
				return "", errors.New("实时语音识别未完成转写")
			}
		case "error":
			return "", errors.New("实时语音识别服务拒绝请求")
		}
	}
}

// pcm16To24 linearly interpolates PCM16 and retains its phase and last sample
// across chunks so frame boundaries do not create discontinuities.
type pcm16To24 struct {
	previous int32
	next     int32
}

func (r *pcm16To24) convert(frame []byte) []byte {
	audio := make([]byte, 0, len(frame)*3/2+2)
	if r.next == 0 {
		r.previous = int32(int16(binary.LittleEndian.Uint16(frame)))
		audio = binary.LittleEndian.AppendUint16(audio, uint16(r.previous))
		r.next = 2
		frame = frame[2:]
	}
	for len(frame) > 0 {
		current := int32(int16(binary.LittleEndian.Uint16(frame)))
		frame = frame[2:]
		for r.next <= 3 {
			sample := (r.previous*(3-r.next) + current*r.next) / 3
			audio = binary.LittleEndian.AppendUint16(audio, uint16(sample))
			r.next += 2
		}
		r.next -= 3
		r.previous = current
	}
	return audio
}
