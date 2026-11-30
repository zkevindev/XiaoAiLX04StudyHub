package tts

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestSynthesize(t *testing.T) {
	if os.Getenv("STUDYHUB_TEST_LIVE_TTS") != "1" {
		t.Skip("set STUDYHUB_TEST_LIVE_TTS=1 to test the external Edge TTS service")
	}
	eng, err := NewEngine(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	p, err := eng.Synthesize(context.Background(), "你好，小智老师", "zh-CN-XiaoxiaoNeural", "+0%")
	if err != nil {
		t.Fatalf("Synthesize error: %v", err)
	}
	t.Logf("Synthesized OK: %s", p)
}

func TestConcurrentCacheAudioPublication(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "shared.mp3")
	const writers = 12
	const audioSize = 192 * 1024
	start := make(chan struct{})
	results := make(chan error, writers)
	for i := range writers {
		go func() {
			<-start
			audio := bytes.Repeat([]byte{byte(i + 1)}, audioSize)
			results <- cacheAudio(path, audio)
		}()
	}
	close(start)
	for range writers {
		if err := <-results; err != nil {
			t.Error(err)
		}
	}
	audio, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(audio) != audioSize || audio[0] == 0 || audio[0] > writers || bytes.Count(audio, audio[:1]) != audioSize {
		t.Fatal("cache entry is incomplete or contains bytes from multiple writers")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "shared.mp3" {
		t.Fatalf("unexpected cache files: %v", entries)
	}
}
