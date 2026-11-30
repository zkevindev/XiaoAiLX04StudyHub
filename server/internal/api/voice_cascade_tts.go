package api

import (
	"context"
	"io"
	"strings"

	"github.com/xiaoailx04/studyhub/internal/asr"
	"github.com/xiaoailx04/studyhub/internal/tts"
)

type cascadeVoiceOptions struct {
	asr       asr.Options
	streamPCM bool
}

type cascadePlaybackResult struct {
	started bool
	err     error
}

func streamCascadeAudio(ctx context.Context, clips <-chan string, synthesize func(context.Context, string, io.Writer) error,
	send func(voiceEvent) error, sendPCM func([]byte) bool) cascadePlaybackResult {
	var result cascadePlaybackResult
	for {
		select {
		case <-ctx.Done():
			result.err = ctx.Err()
			return result
		case text, ok := <-clips:
			if !ok {
				return result
			}
			result.err = func() error {
				clipCtx, cancel := context.WithCancel(ctx)
				defer cancel()
				reader, writer := io.Pipe()
				defer reader.Close()
				go func() {
					_ = writer.CloseWithError(synthesize(clipCtx, text, writer))
				}()
				return tts.DecodeSpeechMP3(reader, func(pcm []byte) error {
					if !result.started {
						if err := send(voiceEvent{Type: "stream_start", AudioFormat: "pcm16"}); err != nil {
							return err
						}
						result.started = true
					}
					if !sendPCM(pcm) {
						return context.Canceled
					}
					return nil
				})
			}()
			if result.err != nil {
				return result
			}
		}
	}
}

func (s *Server) streamCascadeTTS(ctx context.Context, pet string, clips <-chan string,
	send func(voiceEvent) error, sendPCM func([]byte) bool) cascadePlaybackResult {
	voice, _ := s.configuredPetTTSVoice(pet)
	rate := strings.TrimSpace(s.store.GetSetting("tts_rate"))
	return streamCascadeAudio(ctx, clips, func(ctx context.Context, text string, dst io.Writer) error {
		return s.tts.Stream(ctx, text, voice, rate, dst)
	}, send, sendPCM)
}
