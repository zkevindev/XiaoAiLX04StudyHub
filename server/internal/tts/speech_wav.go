package tts

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"

	"github.com/hajimehoshi/go-mp3"
	"github.com/xiaoailx04/studyhub/internal/audio"
)

const speechSampleRate = 24000
const maxSpeechWAVBytes = 16 << 20

// DecodeSpeechMP3 consumes Edge TTS audio and emits mono PCM16 in blocks of at
// most 40 milliseconds. Its MPEG decoder expands mono into two equal channels.
func DecodeSpeechMP3(input io.Reader, emit func([]byte) error) error {
	decoder, err := mp3.NewDecoder(input)
	if err != nil {
		return err
	}
	if decoder.SampleRate() != speechSampleRate {
		return errors.New("unexpected TTS sample rate")
	}

	var stereo [3840]byte
	for {
		n, err := io.ReadFull(decoder, stereo[:])
		if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
			return err
		}
		if n%4 != 0 {
			return errors.New("invalid TTS PCM")
		}
		if n != 0 {
			mono := make([]byte, n/2)
			for i := 0; i < n; i += 4 {
				mono[i/2] = stereo[i]
				mono[i/2+1] = stereo[i+1]
			}
			if err := emit(mono); err != nil {
				return err
			}
		}
		if err != nil {
			return nil
		}
	}
}

func cacheSpeechWAV(ctx context.Context, mp3Path, wavPath string) error {
	source, err := os.Open(mp3Path)
	if err != nil {
		return err
	}
	defer source.Close()

	output, err := os.CreateTemp(filepath.Dir(wavPath), "speech-wav-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(output.Name())
	defer output.Close()

	header := audio.MonoPCM16WAVHeader(speechSampleRate, 0)
	if _, err := output.Seek(int64(len(header)), io.SeekStart); err != nil {
		return err
	}
	var pcmBytes int
	if err := DecodeSpeechMP3(bufio.NewReader(source), func(pcm []byte) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if len(pcm) > maxSpeechWAVBytes-len(header)-pcmBytes {
			return errors.New("TTS WAV too large")
		}
		n, err := output.Write(pcm)
		pcmBytes += n
		return err
	}); err != nil {
		return err
	}
	if pcmBytes == 0 {
		return errors.New("empty TTS WAV")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	header = audio.MonoPCM16WAVHeader(speechSampleRate, uint32(pcmBytes))
	if _, err := output.WriteAt(header[:], 0); err != nil {
		return err
	}
	if err := output.Close(); err != nil {
		return err
	}
	return os.Rename(output.Name(), wavPath)
}
