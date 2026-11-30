package llm

import (
	"context"
	"encoding/json"
	"github.com/xiaoailx04/studyhub/internal/curriculum"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTextbookDraftFiltersInventedAndNonHanWords(t *testing.T) {
	var prompt string
	reply := `{"characters":[{"word":"河","pinyin":"hé"},{"word":"猫","pinyin":"māo"},{"word":"小河","pinyin":""},{"word":"河","pinyin":"hé"}],"words":[{"word":"小河","pinyin":"xiǎo hé"},{"word":"白云","pinyin":"bái yún"},{"word":"不存在","pinyin":""},{"word":"ABC","pinyin":""}]}`
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request chatRequest
		_ = json.NewDecoder(r.Body).Decode(&request)
		prompt = ""
		for _, m := range request.Messages {
			prompt += m.Content
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []map[string]any{{"message": map[string]string{"content": reply}}}})
	}))
	defer upstream.Close()
	c := NewClient()
	p, _ := curriculum.NewProfile(1, "second")
	out, err := c.DraftTextbookLesson(context.Background(), Options{APIKey: "fixture", BaseURL: upstream.URL}, p, "小 河和白云。")
	if err != nil || len(out.Characters) != 1 || out.Characters[0].Word != "河" || len(out.Words) != 2 || !strings.Contains(prompt, "一年级 · 下学期") {
		t.Fatalf("bad source filtering %+v %v %s", out, err, prompt)
	}
	reply = `{"characters":[{"word":"无"}],"words":[]}`
	if _, err := c.DraftTextbookLesson(context.Background(), Options{APIKey: "fixture", BaseURL: upstream.URL}, p, "小河"); err == nil {
		t.Fatal("accepted exclusively hallucinated candidates")
	}
	reply = `broken`
	if _, err := c.DraftTextbookLesson(context.Background(), Options{APIKey: "fixture", BaseURL: upstream.URL}, p, "小河"); err == nil {
		t.Fatal("accepted bad model JSON")
	}
	for _, profile := range []curriculum.Profile{{SchoolGrade: 2, Semester: "first"}, {SchoolGrade: 1, Semester: "all"}} {
		if _, err := c.DraftTextbookLesson(context.Background(), Options{}, profile, "小河"); err == nil {
			t.Fatal("accepted unsupported profile")
		}
	}
}
