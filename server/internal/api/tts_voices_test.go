package api

import (
	"bytes"
	"encoding/json"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/xiaoailx04/studyhub/internal/tts"
)

func TestTTSVoicesEndpointAndUISync(t *testing.T) {
	s, _ := customServer(t)
	w := customRequest(s, "GET", "/api/v1/tts/voices", "", "parent")
	if w.Code != 200 {
		t.Fatalf("GET /api/v1/tts/voices status=%d body=%s", w.Code, w.Body.String())
	}
	var resp struct {
		Zh []tts.VoiceOption `json:"zh"`
		En []tts.VoiceOption `json:"en"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode voices response: %v", err)
	}
	if len(resp.Zh) < 14 || len(resp.En) < 20 {
		t.Fatalf("unexpected voice counts: zh=%d en=%d", len(resp.Zh), len(resp.En))
	}

	rawHTML, err := os.ReadFile("../../web/index.html")
	if err != nil {
		t.Fatalf("read console index.html: %v", err)
	}
	htmlStr := string(rawHTML)
	for _, v := range append(resp.Zh, resp.En...) {
		needle := `value="` + v.ID + `"`
		if !strings.Contains(htmlStr, needle) {
			t.Fatalf("console index.html missing voice option %s", v.ID)
		}
	}
}

func TestTTSCustomVoicePreviewAndValidation(t *testing.T) {
	s, st := customServer(t)
	dir := t.TempDir()
	var err error
	s.tts, err = tts.NewEngine(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetSettings(map[string]string{
		"tts_voice_zh": "zh-CN-XiaoxiaoNeural",
		"tts_voice_en": "en-US-AriaNeural",
		"tts_rate":     "+0%",
	}); err != nil {
		t.Fatal(err)
	}

	text := "一起读故事吧"
	previewVoice := "zh-CN-YunxiaNeural"
	want := cachePetSpeech(t, dir, text, previewVoice, "+0%")
	w := customRequest(s, "GET", "/api/v1/tts?lang=zh&voice="+url.QueryEscape(previewVoice)+"&text="+url.QueryEscape(text), "", "parent")
	if w.Code != 200 || !bytes.Equal(w.Body.Bytes(), want) {
		t.Fatalf("preview voice failed: status=%d len=%d", w.Code, w.Body.Len())
	}

	// Reject malformed / injection voice query before synthesis
	sNil, _ := customServer(t)
	for _, bad := range []string{"bad-voice", "zh-CN-XiaoxiaoNeural'/>", "../../secret"} {
		wBad := customRequest(sNil, "GET", "/api/v1/tts?lang=zh&voice="+url.QueryEscape(bad)+"&text=hi", "", "parent")
		if wBad.Code != 400 {
			t.Fatalf("expected 400 for bad voice %q, got %d", bad, wBad.Code)
		}
	}

	// Settings PUT accepts new voices and rejects malformed voice IDs
	wPutOK := customRequest(s, "PUT", "/api/v1/admin/settings",
		`{"tts_voice_zh":"zh-TW-HsiaoChenNeural","tts_voice_en":"en-GB-MaisieNeural"}`, "parent")
	if wPutOK.Code != 200 {
		t.Fatalf("PUT settings with valid voices failed: %d %s", wPutOK.Code, wPutOK.Body.String())
	}
	if got := st.GetSetting("tts_voice_zh"); got != "zh-TW-HsiaoChenNeural" {
		t.Fatalf("tts_voice_zh not saved: %q", got)
	}
	if got := st.GetSetting("tts_voice_en"); got != "en-GB-MaisieNeural" {
		t.Fatalf("tts_voice_en not saved: %q", got)
	}

	wPutBad := customRequest(s, "PUT", "/api/v1/admin/settings",
		`{"tts_voice_zh":"not-a-valid-voice"}`, "parent")
	if wPutBad.Code != 400 {
		t.Fatalf("expected 400 for invalid tts_voice_zh in settings, got %d", wPutBad.Code)
	}
}

func TestStoryAndPetVoiceOverridesAndRate(t *testing.T) {
	s, st := customServer(t)
	dir := t.TempDir()
	var err error
	s.tts, err = tts.NewEngine(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetSettings(map[string]string{
		"tts_voice_zh": "zh-CN-XiaoxiaoNeural",
		"tts_rate":     "+0%",
	}); err != nil {
		t.Fatal(err)
	}

	// Story scene with no override uses zh voice and default cozy -6% speed.
	storyText := "小狐狸看星星"
	defaultStory := cachePetSpeech(t, dir, storyText, "zh-CN-XiaoxiaoNeural", "-6%")
	w := customRequest(s, "GET", "/api/v1/tts?lang=zh&scene=story&text="+url.QueryEscape(storyText), "", "device")
	if w.Code != 200 || !bytes.Equal(w.Body.Bytes(), defaultStory) {
		t.Fatalf("default story voice/rate mismatch: status=%d", w.Code)
	}

	// Configuring story voice, pet voice, and custom rate via admin settings.
	wSave := customRequest(s, "PUT", "/api/v1/admin/settings",
		`{"tts_rate":"-15%","tts_voice_story":"zh-CN-YunxiaNeural","tts_voice_pet_cat":"zh-CN-liaoning-XiaobeiNeural"}`, "parent")
	if wSave.Code != 200 {
		t.Fatalf("PUT voice/rate settings failed: %d %s", wSave.Code, wSave.Body.String())
	}

	customStory := cachePetSpeech(t, dir, storyText, "zh-CN-YunxiaNeural", "-15%")
	w = customRequest(s, "GET", "/api/v1/tts?lang=zh&scene=story&text="+url.QueryEscape(storyText), "", "device")
	if w.Code != 200 || !bytes.Equal(w.Body.Bytes(), customStory) {
		t.Fatalf("custom story voice/rate mismatch: status=%d", w.Code)
	}

	petText := "喵呜，一起学习吧"
	customCat := cachePetSpeech(t, dir, petText, "zh-CN-liaoning-XiaobeiNeural", "-15%")
	w = customRequest(s, "GET", "/api/v1/tts?lang=zh&pet=cat&text="+url.QueryEscape(petText), "", "device")
	if w.Code != 200 || !bytes.Equal(w.Body.Bytes(), customCat) {
		t.Fatalf("custom cat voice override mismatch: status=%d", w.Code)
	}

	// Dog has no override so it still uses its default Yunxi voice with the new -15% rate.
	defaultDog := cachePetSpeech(t, dir, petText, "zh-CN-YunxiNeural", "-15%")
	w = customRequest(s, "GET", "/api/v1/tts?lang=zh&pet=dog&text="+url.QueryEscape(petText), "", "device")
	if w.Code != 200 || !bytes.Equal(w.Body.Bytes(), defaultDog) {
		t.Fatalf("default dog fallback mismatch: status=%d", w.Code)
	}

	// Reject invalid rate both in query and in settings PUT before synthesis.
	sNil, _ := customServer(t)
	if wBad := customRequest(sNil, "GET", "/api/v1/tts?lang=zh&rate="+url.QueryEscape("+99%'/>")+"&text=hi", "", "parent"); wBad.Code != 400 {
		t.Fatalf("expected 400 for bad rate query, got %d", wBad.Code)
	}
	if wBad := customRequest(s, "PUT", "/api/v1/admin/settings", `{"tts_rate":"fast"}`, "parent"); wBad.Code != 400 {
		t.Fatalf("expected 400 for bad tts_rate setting, got %d", wBad.Code)
	}
}
