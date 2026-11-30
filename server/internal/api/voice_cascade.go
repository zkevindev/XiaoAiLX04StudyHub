package api

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode"

	"github.com/xiaoailx04/studyhub/internal/asr"
	"github.com/xiaoailx04/studyhub/internal/curriculum"
	"github.com/xiaoailx04/studyhub/internal/llm"
)

const (
	cascadeReplyLimit    = 400
	cascadeMaxSegments   = 16
	cascadeSegmentTarget = 72
)

func (s *Server) runStreamingCascadeTurn(ctx context.Context, p curriculum.Profile, pet string, history []llm.ChatTurn,
	asrOpts asr.Options, input <-chan []byte, send func(voiceEvent) bool, sendPCM func([]byte) bool) {
	emit := func(event voiceEvent) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !send(event) {
			return context.Canceled
		}
		return nil
	}
	fail := func(err error, kind, message string) {
		if errors.Is(ctx.Err(), context.Canceled) || errors.Is(err, context.Canceled) {
			return
		}
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			message = "本轮语音处理已超时"
		}
		send(voiceEvent{Type: kind, Text: message})
	}
	question, err := s.asr.TranscribeStream(ctx, asrOpts, input, func(partial string) error {
		if text := voiceTextLimit(partial, 800); text != "" {
			return emit(voiceEvent{Type: "caption_partial", Role: "user", Text: text})
		}
		return nil
	})
	if err != nil {
		fail(err, "turn_error", "语音识别暂时不可用，请再试一次")
		return
	}
	question = voiceTextLimit(question, 800)
	if question == "" {
		fail(nil, "turn_error", "没有听清，请再说一次")
		return
	}
	if err := emit(voiceEvent{Type: "transcript", Text: question}); err != nil {
		fail(err, "turn_error", "本轮语音处理已超时")
		return
	}

	var clips chan string
	var playback chan cascadePlaybackResult
	if sendPCM != nil {
		clips = make(chan string, cascadeMaxSegments)
		playback = make(chan cascadePlaybackResult, 1)
		go func() {
			playback <- s.streamCascadeTTS(ctx, pet, clips, emit, sendPCM)
		}()
	}

	var cursor int
	var segments []string
	sendMP3 := func(text string, first bool) error {
		if first {
			if err := emit(voiceEvent{Type: "stream_start", AudioFormat: "mp3_segments"}); err != nil {
				return err
			}
		}
		return emit(voiceEvent{Type: "audio_segment", Text: text, AudioURL: s.ttsURL(text, "zh") + "&pet=" + pet})
	}
	publishSegments := func(text string, final bool) error {
		runes := []rune(text)
		for cursor < len(runes) {
			remaining := runes[cursor:]
			var length int
			if len(segments) == cascadeMaxSegments-1 {
				if final {
					length = len(remaining)
				}
			} else {
				length = cascadeSegmentLength(remaining, final)
			}
			if length == 0 {
				break
			}
			cursor += length
			segment := strings.TrimSpace(string(remaining[:length]))
			if strings.IndexFunc(segment, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsSymbol(r) }) < 0 {
				continue
			}
			if clips != nil {
				clips <- segment
			} else if err := sendMP3(segment, len(segments) == 0); err != nil {
				return err
			}
			segments = append(segments, segment)
		}
		return nil
	}
	opts := s.llmOptionsForPurpose("voice_chat")
	opts.StreamCompatible = true
	var lastCaption time.Time
	opts.OnText = func(update string) error {
		answer := voiceTextLimit(update, cascadeReplyLimit)
		if time.Since(lastCaption) >= 80*time.Millisecond {
			lastCaption = time.Now()
			if err := emit(voiceEvent{Type: "caption_partial", Role: "assistant", Text: answer}); err != nil {
				return err
			}
		}
		return publishSegments(answer, false)
	}
	answer, _, weatherHandled, err := s.answerWeather(ctx, opts, question, history)
	if !weatherHandled {
		client := s.llm
		if client == nil {
			client = llm.NewClient()
		}
		answer, err = client.AskWithHistoryForProfile(ctx, opts, p, "general", history, question)
	}
	answer = voiceTextLimit(answer, cascadeReplyLimit)
	if err == nil && answer != "" {
		err = publishSegments(answer, true)
	}
	playable := len(segments) > 0
	if clips != nil {
		close(clips)
		result := <-playback
		playable = result.started
		if result.err != nil && !result.started && ctx.Err() == nil {
			// Older playback is still useful if decoding fails before any PCM
			// has gone out. A reply can use only one format once audio starts.
			for i, segment := range segments {
				if sendErr := sendMP3(segment, i == 0); sendErr != nil {
					err = sendErr
					break
				}
				playable = true
			}
		} else if err == nil {
			err = result.err
		}
	}
	if err != nil || answer == "" || !playable {
		message := "回复暂时不可用，请再试一次"
		kind := "turn_error"
		if playable {
			kind = "stream_end"
			message = "回复提前结束，已保留收到的内容"
		} else if weatherHandled {
			message = "天气查询暂时无法完成，请稍后重试"
		}
		fail(err, kind, message)
		return
	}
	if err := emit(voiceEvent{Type: "assistant_transcript", Text: answer}); err != nil {
		fail(err, "stream_end", "回复提前结束，已保留收到的内容")
		return
	}
	send(voiceEvent{Type: "stream_end"})
}

func cascadeSegmentLength(text []rune, final bool) int {
	// Sentences can be released as soon as punctuation arrives. An ASCII period
	// needs a following space or end-of-answer to avoid splitting a decimal.
	end := min(len(text), cascadeSegmentTarget)
	wordBreak := 0
	for i, r := range text[:end] {
		switch {
		case strings.ContainsRune("。！？!?；;\n", r):
			return i + 1
		case r == '.' && ((i+1 < len(text) && unicode.IsSpace(text[i+1])) || (final && i+1 == len(text))):
			return i + 1
		case i >= cascadeSegmentTarget/2 && (unicode.IsSpace(r) || r == '，' || r == ','):
			wordBreak = i + 1
		}
	}
	if len(text) < cascadeSegmentTarget {
		if final {
			return len(text)
		}
		return 0
	}
	if wordBreak != 0 {
		return wordBreak
	}
	return end
}
