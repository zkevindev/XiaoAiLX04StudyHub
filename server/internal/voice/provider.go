// Package voice adapts streaming audio models to StudyHub's device protocol.
package voice

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"time"

	"github.com/gorilla/websocket"
	"github.com/xiaoailx04/studyhub/internal/llm"
)

var ErrInterrupted = errors.New("voice provider interrupted the response")

// LiveProvider accepts 16 kHz mono PCM16 and emits 24 kHz mono PCM16 and captions.
type LiveProvider interface {
	Run(context.Context, string, []llm.ChatTurn, <-chan []byte, func(Event) error) error
}

type Event struct {
	Role     string
	Text     string
	Final    bool
	Snapshot bool // interim text replaces the previous caption instead of appending
	PCM      []byte
	Usage    *Usage // internal metering, independent of audio and captions
}

type connection struct {
	*websocket.Conn
	stop func() bool
}

func dial(ctx context.Context, endpoint string, headers http.Header) (*connection, error) {
	dialer := *websocket.DefaultDialer
	dialer.HandshakeTimeout = 6 * time.Second
	conn, resp, err := dialer.DialContext(ctx, endpoint, headers)
	if err != nil {
		if resp != nil && resp.Body != nil {
			resp.Body.Close()
		}
		return nil, errors.New("voice provider connection failed")
	}
	conn.SetReadLimit(512 * 1024)
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetReadDeadline(deadline)
	}
	return &connection{conn, context.AfterFunc(ctx, func() { _ = conn.Close() })}, nil
}

func (c *connection) close() {
	c.stop()
	_ = c.Close()
}

func (c *connection) write(value any) error {
	_ = c.SetWriteDeadline(time.Now().Add(5 * time.Second))
	return c.WriteJSON(value)
}

func (c *connection) writeBinary(frame []byte) error {
	_ = c.SetWriteDeadline(time.Now().Add(5 * time.Second))
	return c.WriteMessage(websocket.BinaryMessage, frame)
}

func sendInput(ctx context.Context, input <-chan []byte, send func([]byte) error) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case pcm, ok := <-input:
			if !ok {
				return nil
			}
			if err := send(pcm); err != nil {
				return err
			}
		}
	}
}

const voiceFramePCMBytes = 640 // 20 ms of 16 kHz mono PCM16

// Upload voice at capture speed. After the device's local VAD ends its turn,
// keep the provider's VAD clock running using generated silence.
func sendPCMWithSilence(ctx context.Context, input <-chan []byte, inputSent chan<- struct{}, write func([]byte) error) error {
	clock := time.NewTicker(20 * time.Millisecond)
	defer clock.Stop()
	send := func(frame []byte) error {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-clock.C:
		}
		return write(frame)
	}
	if err := sendInput(ctx, input, func(pcm []byte) error {
		if len(pcm)%voiceFramePCMBytes != 0 {
			return errors.New("invalid input PCM frame size")
		}
		for offset := 0; offset < len(pcm); offset += voiceFramePCMBytes {
			if err := send(pcm[offset : offset+voiceFramePCMBytes]); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return err
	}
	close(inputSent)
	var silence [voiceFramePCMBytes]byte
	for {
		if err := send(silence[:]); err != nil {
			return err
		}
	}
}

func shortDeadline(ctx context.Context) time.Time {
	next := time.Now().Add(time.Second)
	if deadline, ok := ctx.Deadline(); ok && deadline.Before(next) {
		return deadline
	}
	return next
}

func decodePCM(value string) ([]byte, error) {
	pcm, err := base64.StdEncoding.DecodeString(value)
	if err != nil || len(pcm)%2 != 0 {
		return nil, errors.New("invalid provider PCM16")
	}
	return pcm, nil
}
