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

func TestProfilePromptsUseActualYearAndSemester(t *testing.T) {
	var captured string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req chatRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
		}
		captured = ""
		for _, m := range req.Messages {
			captured += m.Content
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []map[string]any{{"message": map[string]string{"content": `{"title":"原创测试","content":"本地模拟内容","moral":"保持好奇"}`}}}})
	}))
	defer upstream.Close()
	c := NewClient()
	opts := Options{APIKey: "fixture", BaseURL: upstream.URL}
	p, _ := curriculum.NewProfile(8, "second")
	if _, err := c.AskForProfile(context.Background(), opts, p, "chinese", "本地测试问题"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(captured, "初二 · 下学期") {
		t.Fatalf("missing exact context %s", captured)
	}
	if _, err := c.GenerateStoryForProfile(context.Background(), opts, p, "森林", "custom"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(captured, "初二 · 下学期") || !strings.Contains(captured, "共享兴趣故事") {
		t.Fatal("story falsely aligned or wrong year")
	}
}
