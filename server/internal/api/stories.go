package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode"

	"github.com/mozillazg/go-pinyin"
	"github.com/xiaoailx04/studyhub/internal/store"
)

type RubyChar struct {
	C string `json:"c"`
	P string `json:"p,omitempty"`
}

type StoryDTO struct {
	store.Story
	Shared         bool         `json:"shared"`
	NotCurriculum  bool         `json:"not_curriculum"`
	RubyTitle      []RubyChar   `json:"ruby_title"`
	Paragraphs     []string     `json:"paragraphs"`
	RubyParagraphs [][]RubyChar `json:"ruby_paragraphs"`
	TTSURLs        []string     `json:"tts_urls"`
}

func annotatePinyin(text string) []RubyChar {
	args := pinyin.NewArgs()
	args.Style = pinyin.Tone
	runes := []rune(text)
	out := make([]RubyChar, 0, len(runes))
	for _, r := range runes {
		ch := string(r)
		if unicode.Is(unicode.Han, r) {
			py := pinyin.SinglePinyin(r, args)
			p := ""
			if len(py) > 0 {
				p = py[0]
			}
			out = append(out, RubyChar{C: ch, P: p})
		} else {
			out = append(out, RubyChar{C: ch})
		}
	}
	return out
}

func (s *Server) toStoryDTO(st store.Story) StoryDTO {
	rawParas := strings.Split(strings.ReplaceAll(st.Content, "\r\n", "\n"), "\n")
	paras := make([]string, 0, len(rawParas)+1)
	rubys := make([][]RubyChar, 0, len(rawParas)+1)
	urls := make([]string, 0, len(rawParas)+1)

	intro := "下面为你讲一个故事：" + st.Title + "。"
	for _, p := range rawParas {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		paras = append(paras, p)
		rubys = append(rubys, annotatePinyin(p))
		spoken := p
		if len(paras) == 1 {
			spoken = intro + p
		}
		urls = append(urls, fmt.Sprintf("/api/v1/tts?lang=zh&scene=story&text=%s", url.QueryEscape(spoken)))
	}
	if st.Moral != "" {
		closing := "故事讲完啦。小道理：" + st.Moral
		urls = append(urls, fmt.Sprintf("/api/v1/tts?lang=zh&scene=story&text=%s", url.QueryEscape(closing)))
		moralLine := "小收获：" + st.Moral
		paras = append(paras, moralLine)
		rubys = append(rubys, annotatePinyin(moralLine))
	}
	return StoryDTO{
		Story:  st,
		Shared: true, NotCurriculum: true,
		RubyTitle:      annotatePinyin(st.Title),
		Paragraphs:     paras,
		RubyParagraphs: rubys,
		TTSURLs:        urls,
	}
}

func (s *Server) handleListStories(w http.ResponseWriter, r *http.Request) {
	if _, err := s.queryProfile(r); err != nil {
		writeError(w, 400, err.Error())
		return
	}
	cat := r.URL.Query().Get("category")
	list, err := s.store.ListStories(cat)
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}
	dtos := make([]StoryDTO, 0, len(list))
	for _, st := range list {
		dtos = append(dtos, s.toStoryDTO(st))
	}
	writeJSON(w, 200, map[string]any{"items": dtos, "shared": true, "not_curriculum": true})
}

func (s *Server) handleGenerateStory(w http.ResponseWriter, r *http.Request) {
	var topic, category string
	profile := s.currentProfile()
	ct := r.Header.Get("Content-Type")
	if strings.Contains(ct, "multipart/form-data") {
		if err := r.ParseMultipartForm(12 << 20); err != nil {
			writeError(w, 400, "语音表单解析失败")
			return
		}
		p, err := s.requestProfile(r.FormValue("grade_level"), r.FormValue("school_grade"), r.FormValue("semester"))
		if err != nil {
			writeError(w, 400, err.Error())
			return
		}
		profile = p
		category = strings.TrimSpace(r.FormValue("category"))
		file, header, err := r.FormFile("audio")
		if err != nil {
			writeError(w, 400, "缺少语音文件")
			return
		}
		defer file.Close()
		audioBytes, _ := io.ReadAll(io.LimitReader(file, 10<<20))
		spoken, err := s.asr.Transcribe(r.Context(), s.effectiveASROptions(), header.Filename, audioBytes)
		if err != nil {
			writeError(w, 502, err.Error())
			return
		}
		topic = strings.TrimSpace(spoken)
	} else {
		var req struct {
			Topic       string `json:"topic"`
			Category    string `json:"category"`
			GradeLevel  string `json:"grade_level"`
			SchoolGrade *int   `json:"school_grade"`
			Semester    string `json:"semester"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, 400, "JSON 格式错误")
			return
		}
		year := ""
		if req.SchoolGrade != nil {
			year = strconv.Itoa(*req.SchoolGrade)
		}
		p, err := s.requestProfile(req.GradeLevel, year, req.Semester)
		if err != nil {
			writeError(w, 400, err.Error())
			return
		}
		profile = p
		topic = strings.TrimSpace(req.Topic)
		category = strings.TrimSpace(req.Category)
	}

	if topic == "" {
		topic = "一只勇敢又爱问为什么的小恐龙"
	}
	if category == "" {
		category = "custom"
	}

	gen, err := s.llm.GenerateStoryForProfile(r.Context(), s.llmOptionsForPurpose("story_generate"), profile, topic, category)
	if err != nil {
		writeError(w, 502, err.Error())
		return
	}
	created, err := s.store.CreateStory(store.Story{
		Category: category,
		Title:    gen.Title,
		Content:  gen.Content,
		Moral:    gen.Moral,
		IsAI:     true,
	})
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}
	writeJSON(w, 201, s.toStoryDTO(created))
}

func (s *Server) handleCreateStory(w http.ResponseWriter, r *http.Request) {
	var st store.Story
	if err := json.NewDecoder(r.Body).Decode(&st); err != nil {
		writeError(w, 400, "JSON 格式错误")
		return
	}
	st.Title = strings.TrimSpace(st.Title)
	st.Content = strings.TrimSpace(st.Content)
	if st.Title == "" || st.Content == "" {
		writeError(w, 400, "故事标题和正文不能为空")
		return
	}
	created, err := s.store.CreateStory(st)
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}
	writeJSON(w, 201, s.toStoryDTO(created))
}

func (s *Server) handleDeleteStory(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, 400, "无效的 ID")
		return
	}
	if err := s.store.DeleteStory(id); err != nil {
		writeError(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) handleAdminPlayStoryOnDevice(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, 400, "无效的 ID")
		return
	}
	var req struct {
		DeviceID string `json:"device_id"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	st, err := s.store.GetStory(id)
	if err != nil {
		writeError(w, 404, "故事不存在")
		return
	}
	dto := s.toStoryDTO(st)
	ev := DeviceEvent{
		Type:    "play_story",
		Message: "家长为你点播了故事：《" + st.Title + "》",
		Data:    dto,
	}
	delivered, targeted := s.sendDeviceEvent(req.DeviceID, ev)
	if targeted && !delivered {
		writeError(w, 409, "指定设备当前离线，无法推送故事")
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "story": dto})
}
