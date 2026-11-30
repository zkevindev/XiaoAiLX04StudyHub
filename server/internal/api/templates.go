package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/xiaoailx04/studyhub/internal/store"
)

type templateRequest struct {
	Name  string               `json:"name"`
	Items []store.TemplateItem `json:"items"`
}

func (s *Server) readValidatedTemplate(w http.ResponseWriter, r *http.Request) (templateRequest, json.RawMessage, bool) {
	var req templateRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil {
		writeError(w, 400, "模板格式不正确或内容过长")
		return req, nil, false
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		writeError(w, 400, "模板格式不正确")
		return req, nil, false
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" || utf8.RuneCountInString(req.Name) > 100 {
		writeError(w, 400, "模板名称请填写1到100个字")
		return req, nil, false
	}
	if len(req.Items) < 1 || len(req.Items) > 50 {
		writeError(w, 400, "模板应包含1到50项任务")
		return req, nil, false
	}
	for i := range req.Items {
		item := &req.Items[i]
		item.Title = strings.TrimSpace(item.Title)
		item.Subject = strings.TrimSpace(item.Subject)
		item.ActionType = strings.TrimSpace(item.ActionType)
		item.ActionPayload = strings.TrimSpace(item.ActionPayload)
		if err := validateTemplateItem(*item); err != nil {
			writeError(w, 400, fmt.Sprintf("第%d项：%s", i+1, err))
			return req, nil, false
		}
		if err := s.validateTextbookTodo(store.Todo{Subject: item.Subject, ActionType: item.ActionType, ActionPayload: item.ActionPayload}); err != nil {
			writeError(w, 400, fmt.Sprintf("第%d项：教材听写需绑定当前已发布课程及对应词表", i+1))
			return req, nil, false
		}
	}
	raw, err := json.Marshal(req.Items)
	if err != nil {
		writeError(w, 400, "模板内容无法保存")
		return req, nil, false
	}
	return req, raw, true
}
func validateTemplateItem(item store.TemplateItem) error {
	if item.Title == "" || utf8.RuneCountInString(item.Title) > 200 {
		return fmt.Errorf("任务标题请填写1到200个字")
	}
	switch item.Subject {
	case "general", "chinese", "english", "math", "focus", "music":
	default:
		return fmt.Errorf("请选择有效学科")
	}
	switch item.ActionType {
	case "plain", "english_words", "chinese_dictation", "math_quiz", "focus_timer", "music":
	default:
		return fmt.Errorf("请选择有效任务类型")
	}
	if item.EstimatedMin < 1 || item.EstimatedMin > 120 {
		return fmt.Errorf("预计时长应为1到120分钟")
	}
	var payload map[string]json.RawMessage
	if err := json.Unmarshal([]byte(item.ActionPayload), &payload); err != nil || payload == nil {
		return fmt.Errorf("任务参数应为JSON对象字符串，空参数请填写{}")
	}
	for key, bounds := range map[string][2]int64{"list_id": {0, 1<<63 - 1}, "count": {1, 30}, "minutes": {1, 120}} {
		if value, present := payload[key]; present {
			var number int64
			if strings.TrimSpace(string(value)) == "null" || json.Unmarshal(value, &number) != nil || number < bounds[0] || number > bounds[1] {
				return fmt.Errorf("参数%s应为%d到%d的整数", key, bounds[0], bounds[1])
			}
		}
	}
	if value, present := payload["difficulty"]; present {
		var difficulty string
		if json.Unmarshal(value, &difficulty) != nil || (difficulty != "easy" && difficulty != "standard" && difficulty != "hard") {
			return fmt.Errorf("数学难度请选择easy、standard或hard")
		}
	}
	return nil
}
func (s *Server) handleUpdateTemplate(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, 400, "模板编号不正确")
		return
	}
	req, raw, ok := s.readValidatedTemplate(w, r)
	if !ok {
		return
	}
	updated, err := s.store.UpdateTemplate(id, req.Name, raw)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, 404, "该模板已不存在，请刷新列表")
		return
	}
	if err != nil {
		writeError(w, 500, "模板暂未保存，请稍后重试")
		return
	}
	writeJSON(w, 200, updated)
}

// Only textbook bindings are rechecked when applying an existing definition.
// Legacy ordinary templates keep their previous dispatch behavior.
func (s *Server) validateTemplateTextbookBindings(items json.RawMessage) error {
	var entries []store.TemplateItem
	if err := json.Unmarshal(items, &entries); err != nil {
		return fmt.Errorf("模板内容不正确")
	}
	for _, item := range entries {
		if err := s.validateTextbookTodo(store.Todo{Subject: item.Subject, ActionType: item.ActionType, ActionPayload: item.ActionPayload}); err != nil {
			return fmt.Errorf("模板中的教材课文已变更或尚未发布，请编辑模板后再下发")
		}
	}
	return nil
}
