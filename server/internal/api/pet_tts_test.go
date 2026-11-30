package api

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/xiaoailx04/studyhub/internal/tts"
)

func cachePetSpeech(t *testing.T, dir, text, voice, rate string) []byte {
	t.Helper()
	payload := []byte(strings.Repeat(voice+"|"+rate+";", 20))
	hash := sha256.Sum256([]byte(voice + "|" + rate + "|" + text))
	if err := os.WriteFile(filepath.Join(dir, hex.EncodeToString(hash[:16])+".mp3"), payload, 0600); err != nil {
		t.Fatal(err)
	}
	return payload
}

func TestPetTTSVoicesAndExistingDefaults(t *testing.T) {
	s, st := customServer(t)
	dir := t.TempDir()
	var err error
	s.tts, err = tts.NewEngine(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetSettings(map[string]string{"tts_voice_zh": "zh-CN-XiaoruiNeural", "tts_voice_en": "en-US-AriaNeural", "tts_rate": "-5%"}); err != nil {
		t.Fatal(err)
	}
	text := "一起开始今天的小练习"
	voices := map[string]string{"cat": "zh-CN-XiaoxiaoNeural", "dog": "zh-CN-YunxiNeural", "bunny": "zh-CN-XiaoyiNeural"}
	bodies := map[string][]byte{}
	for pet, voice := range voices {
		bodies[pet] = cachePetSpeech(t, dir, text, voice, "-5%")
		w := customRequest(s, "GET", "/api/v1/tts?lang=zh&pet="+pet+"&text="+url.QueryEscape(text), "", "device")
		if w.Code != 200 || w.Header().Get("Content-Type") != "audio/mpeg" || !bytes.Equal(w.Body.Bytes(), bodies[pet]) {
			t.Fatalf("pet %s: status %d, unexpected audio", pet, w.Code)
		}
	}
	if bytes.Equal(bodies["cat"], bodies["dog"]) || bytes.Equal(bodies["cat"], bodies["bunny"]) || bytes.Equal(bodies["dog"], bodies["bunny"]) {
		t.Fatal("Companions must not share a cache entry")
	}
	normal := cachePetSpeech(t, dir, text, "zh-CN-XiaoruiNeural", "-5%")
	english := cachePetSpeech(t, dir, text, "en-US-AriaNeural", "-5%")
	for _, tc := range []struct {
		query string
		want  []byte
	}{{"lang=zh", normal}, {"lang=en", english}, {"lang=en&pet=dog", english}} {
		w := customRequest(s, "GET", "/api/v1/tts?"+tc.query+"&text="+url.QueryEscape(text), "", "device")
		if w.Code != 200 || !bytes.Equal(w.Body.Bytes(), tc.want) {
			t.Fatalf("Existing voice behavior changed for %s: %d", tc.query, w.Code)
		}
	}
	// A new speed produces a separate cache entry even for the same pet and text.
	fast := cachePetSpeech(t, dir, text, voices["cat"], "+10%")
	w := customRequest(s, "GET", "/api/v1/tts?lang=zh&pet=cat&rate=%2B10%25&text="+url.QueryEscape(text), "", "parent")
	if w.Code != 200 || !bytes.Equal(w.Body.Bytes(), fast) {
		t.Fatalf("Rate-specific cache mismatch: %d", w.Code)
	}
	// A settings change must take effect on the next request, not reuse a pet's prior rate.
	if err := st.SetSettings(map[string]string{"tts_rate": "+10%"}); err != nil {
		t.Fatal(err)
	}
	w = customRequest(s, "GET", "/api/v1/tts?pet=cat&text="+url.QueryEscape(text), "", "device")
	if w.Code != 200 || !bytes.Equal(w.Body.Bytes(), fast) {
		t.Fatalf("Configured rate change reused old audio: %d", w.Code)
	}
}

func TestPetTTSRejectsUnknownCompanionsBeforeSynthesis(t *testing.T) {
	s, _ := customServer(t) // A nil synthesis engine proves rejected requests cannot call it.
	for _, kind := range []string{"fox", "CAT", "../../secret", "https://example.com/voice", "cat'/>"} {
		w := customRequest(s, "GET", "/api/v1/tts?pet="+url.QueryEscape(kind)+"&text=test", "", "device")
		if w.Code != 400 {
			t.Fatalf("pet=%q status=%d", kind, w.Code)
		}
	}
	if w := customRequest(s, "GET", "/api/v1/tts?pet=cat&text=test", "", ""); w.Code != 401 {
		t.Fatalf("Pet audio requires device/admin auth, got %d", w.Code)
	}
}

func TestPetTTSRevalidationTracksVoiceAndSettings(t *testing.T) {
	s, st := customServer(t)
	dir := t.TempDir()
	var err error
	s.tts, err = tts.NewEngine(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetSettings(map[string]string{"tts_rate": "-5%", "tts_voice_zh": "zh-CN-XiaoruiNeural"}); err != nil {
		t.Fatal(err)
	}
	text := "一起学习"
	path := "/api/v1/tts?pet=cat&text=" + url.QueryEscape(text)
	first := cachePetSpeech(t, dir, text, "zh-CN-XiaoxiaoNeural", "-5%")
	w := customRequest(s, "GET", path, "", "device")
	etag := w.Header().Get("ETag")
	if w.Code != 200 || etag == "" || w.Header().Get("Cache-Control") != "private, no-cache" || !bytes.Equal(w.Body.Bytes(), first) {
		t.Fatal("TTS must expose representation-aware revalidation")
	}
	request := func(path, tag string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", path, nil)
		r.Header.Set("X-Device-Token", s.cfg.DeviceToken)
		r.Header.Set("If-None-Match", tag)
		out := httptest.NewRecorder()
		s.Handler().ServeHTTP(out, r)
		return out
	}
	if cached := request(path, etag); cached.Code != 304 || cached.Body.Len() != 0 {
		t.Fatalf("Same audio can use 304, got %d", cached.Code)
	}
	second := cachePetSpeech(t, dir, text, "zh-CN-YunxiNeural", "-5%")
	if changed := request("/api/v1/tts?pet=dog&text="+url.QueryEscape(text), etag); changed.Code != 200 || changed.Header().Get("ETag") == etag || !bytes.Equal(changed.Body.Bytes(), second) {
		t.Fatal("A different pet must not validate the old pet's audio")
	}
	fast := cachePetSpeech(t, dir, text, "zh-CN-XiaoxiaoNeural", "+10%")
	if err := st.SetSettings(map[string]string{"tts_rate": "+10%"}); err != nil {
		t.Fatal(err)
	}
	if changed := request(path, etag); changed.Code != 200 || changed.Header().Get("ETag") == etag || !bytes.Equal(changed.Body.Bytes(), fast) {
		t.Fatal("A configured speed change must invalidate prior audio")
	}
	normalPath := "/api/v1/tts?lang=zh&text=" + url.QueryEscape(text)
	cachePetSpeech(t, dir, text, "zh-CN-XiaoruiNeural", "+10%")
	w = customRequest(s, "GET", normalPath, "", "device")
	normalETag := w.Header().Get("ETag")
	gentle := cachePetSpeech(t, dir, text, "zh-CN-XiaoyiNeural", "+10%")
	if err := st.SetSettings(map[string]string{"tts_voice_zh": "zh-CN-XiaoyiNeural"}); err != nil {
		t.Fatal(err)
	}
	if changed := request(normalPath, normalETag); changed.Code != 200 || changed.Header().Get("ETag") == normalETag || !bytes.Equal(changed.Body.Bytes(), gentle) {
		t.Fatal("A configured normal voice change must invalidate prior audio")
	}
}
