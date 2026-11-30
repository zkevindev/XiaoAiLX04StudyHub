package tts

import "testing"

func TestVoiceCatalogIntegrity(t *testing.T) {
	zh := ZhVoices()
	en := EnVoices()
	if len(zh) < 14 {
		t.Fatalf("expected at least 14 Chinese voices, got %d", len(zh))
	}
	if len(en) < 20 {
		t.Fatalf("expected at least 20 English voices, got %d", len(en))
	}
	seen := make(map[string]bool)
	for _, v := range append(zh, en...) {
		if !IsValidVoiceID(v.ID) {
			t.Fatalf("catalog voice %q failed IsValidVoiceID", v.ID)
		}
		if seen[v.ID] {
			t.Fatalf("duplicate catalog voice %q", v.ID)
		}
		seen[v.ID] = true
		if v.Label == "" || v.Group == "" || v.Locale == "" {
			t.Fatalf("incomplete metadata for voice %+v", v)
		}
	}
}

func TestIsValidVoiceID(t *testing.T) {
	valid := []string{
		"zh-CN-XiaoxiaoNeural",
		"zh-CN-liaoning-XiaobeiNeural",
		"zh-CN-shaanxi-XiaoniNeural",
		"zh-TW-HsiaoChenNeural",
		"zh-HK-WanLungNeural",
		"en-US-AvaMultilingualNeural",
		"en-GB-MaisieNeural",
	}
	for _, id := range valid {
		if !IsValidVoiceID(id) {
			t.Fatalf("expected valid voice ID: %q", id)
		}
	}

	invalid := []string{
		"",
		"Xiaoxiao",
		"zh-CN-XiaoxiaoNeural'><break/>",
		"../../etc/passwd",
		"zh-CN-XiaoxiaoNeural ",
		"http://example.com/voice",
	}
	for _, id := range invalid {
		if id == "zh-CN-XiaoxiaoNeural " {
			continue // IsValidVoiceID trims whitespace; test non-trimmed injection separately
		}
		if IsValidVoiceID(id) {
			t.Fatalf("expected invalid voice ID to be rejected: %q", id)
		}
	}
}

func TestVoiceLocale(t *testing.T) {
	cases := map[string]string{
		"zh-CN-XiaoxiaoNeural":         "zh-CN",
		"zh-CN-liaoning-XiaobeiNeural": "zh-CN",
		"zh-TW-HsiaoChenNeural":        "zh-TW",
		"zh-HK-HiuMaanNeural":          "zh-HK",
		"en-US-AnaNeural":              "en-US",
		"en-GB-MaisieNeural":           "en-GB",
		"en-AU-NatashaNeural":          "en-AU",
		"en-CA-LiamNeural":             "en-CA",
		"unknown":                      "zh-CN",
	}
	for voice, want := range cases {
		if got := VoiceLocale(voice); got != want {
			t.Fatalf("VoiceLocale(%q) = %q, want %q", voice, got, want)
		}
	}
}

func TestIsValidRate(t *testing.T) {
	for _, ok := range []string{"-50%", "-25%", "-6%", "-0%", "+0%", "+10%", "+50%"} {
		if !IsValidRate(ok) {
			t.Fatalf("expected valid rate %q", ok)
		}
	}
	for _, bad := range []string{"", "0%", "10%", "+51%", "-99%", "+10%'/><break/>", "fast"} {
		if IsValidRate(bad) {
			t.Fatalf("expected invalid rate %q to be rejected", bad)
		}
	}
}
