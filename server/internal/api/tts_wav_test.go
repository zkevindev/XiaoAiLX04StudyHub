package api

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/xiaoailx04/studyhub/internal/tts"
)

func TestTTSWAVIsOptInAndRevalidatesSeparately(t *testing.T) {
	s, st := customServer(t)
	cache := t.TempDir()
	var err error
	s.tts, err = tts.NewEngine(cache)
	if err != nil {
		t.Fatal(err)
	}
	const text = "wave-test"
	const voice = "zh-CN-XiaoxiaoNeural"
	if err := st.SetSettings(map[string]string{"tts_voice_zh": voice, "tts_rate": "+0%"}); err != nil {
		t.Fatal(err)
	}
	fixture, err := os.ReadFile("testdata/cascade-tone.mp3")
	if err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256([]byte(voice + "|+0%|" + text))
	source := filepath.Join(cache, hex.EncodeToString(hash[:16])+".mp3")
	if err := os.WriteFile(source, fixture, 0600); err != nil {
		t.Fatal(err)
	}

	const path = "/api/v1/tts?text=" + text
	request := func(format, etag string) *httptest.ResponseRecorder {
		query := path + format
		req := httptest.NewRequest("GET", query, nil)
		req.Header.Set("X-Device-Token", s.cfg.DeviceToken)
		req.Header.Set("If-None-Match", etag)
		out := httptest.NewRecorder()
		s.Handler().ServeHTTP(out, req)
		return out
	}
	for _, format := range []string{"", "&format=mp3"} {
		out := request(format, "")
		if out.Code != http.StatusOK || out.Header().Get("Content-Type") != "audio/mpeg" || !bytes.Equal(out.Body.Bytes(), fixture) {
			t.Fatalf("existing MP3 response changed for %q: %d, %v", format, out.Code, out.Header())
		}
	}
	mp3ETag := request("", "").Header().Get("ETag")
	response := request("&format=wav", mp3ETag)
	wav := response.Body.Bytes()
	wavETag := response.Header().Get("ETag")
	if response.Code != http.StatusOK || response.Header().Get("Content-Type") != "audio/wav" ||
		response.Header().Get("Content-Length") != strconv.Itoa(len(wav)) ||
		wavETag == "" || wavETag == mp3ETag {
		t.Fatalf("unexpected WAV status or headers: %d, %v", response.Code, response.Header())
	}
	if len(wav) <= 44 || string(wav[:4]) != "RIFF" || string(wav[8:12]) != "WAVE" ||
		binary.LittleEndian.Uint32(wav[4:8]) != uint32(len(wav)-8) ||
		binary.LittleEndian.Uint16(wav[20:22]) != 1 || binary.LittleEndian.Uint16(wav[22:24]) != 1 ||
		binary.LittleEndian.Uint32(wav[24:28]) != 24000 ||
		binary.LittleEndian.Uint16(wav[34:36]) != 16 || string(wav[36:40]) != "data" ||
		binary.LittleEndian.Uint32(wav[40:44]) != uint32(len(wav)-44) {
		t.Fatal("WAV is not complete 24 kHz mono PCM16")
	}
	if err := os.Remove(source); err != nil {
		t.Fatal(err)
	}
	if cached := request("&format=wav", wavETag); cached.Code != http.StatusNotModified || cached.Body.Len() != 0 {
		t.Fatalf("cached WAV requires MP3 or lost its validator: %d", cached.Code)
	}
	if rejected := customRequest(s, "GET", path+"&format=wav", "", ""); rejected.Code != http.StatusUnauthorized {
		t.Fatalf("WAV bypassed TTS authorization: %d", rejected.Code)
	}
}
