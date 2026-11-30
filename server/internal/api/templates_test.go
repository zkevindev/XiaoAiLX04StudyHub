package api

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/xiaoailx04/studyhub/internal/store"
)

func templateJSON(t *testing.T, name string, items []store.TemplateItem) string {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"name": name, "items": items})
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}
func validTemplateItem() store.TemplateItem {
	return store.TemplateItem{Title: "阅读20分钟", Subject: "focus", ActionType: "focus_timer", ActionPayload: `{"minutes":20,"legacy_focus":{"mode":"quiet"},"unrecognized_number":9007199254740993123456789}`, EstimatedMin: 20}
}
func TestTemplateEditorAuthUpdateAndApply(t *testing.T) {
	s, st := customServer(t)
	item := validTemplateItem()
	body := templateJSON(t, "  阅读清单  ", []store.TemplateItem{item})
	for _, auth := range []string{"", "device"} {
		for _, method := range []string{"POST", "PUT"} {
			path := "/api/v1/admin/templates"
			if method == "PUT" {
				path += "/1"
			}
			if w := customRequest(s, method, path, body, auth); w.Code != 401 {
				t.Fatalf("auth=%s %s status %d", auth, method, w.Code)
			}
		}
	}
	w := customRequest(s, "POST", "/api/v1/admin/templates", body, "parent")
	if w.Code != 201 {
		t.Fatalf("create %d %s", w.Code, w.Body.String())
	}
	var original store.TodoTemplate
	if err := json.Unmarshal(w.Body.Bytes(), &original); err != nil {
		t.Fatal(err)
	}
	if original.Name != "阅读清单" {
		t.Fatal("name not normalized")
	}
	w = customRequest(s, "POST", "/api/v1/todos/apply-template", fmt.Sprintf(`{"template_id":%d,"date":"2026-12-11"}`, original.ID), "parent")
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	oldTodos, _ := st.ListTodos("2026-12-11")
	if len(oldTodos) != 1 {
		t.Fatal("missing original dispatch")
	}
	_, err := st.UpdateTodo(oldTodos[0].ID, map[string]any{"status": "done"})
	if err != nil {
		t.Fatal(err)
	}
	before, _ := st.ListTemplates()
	item.Title = "完成新的口算练习"
	item.Subject = "math"
	item.ActionType = "math_quiz"
	item.ActionPayload = `{"count":12,"difficulty":"standard","ai":true,"school_grade":1,"semester":"second","extension":{"keep":[1,"x"]}}`
	item.EstimatedMin = 12
	w = customRequest(s, "PUT", fmt.Sprintf("/api/v1/admin/templates/%d", original.ID), templateJSON(t, "新版清单", []store.TemplateItem{item}), "parent")
	if w.Code != 200 {
		t.Fatalf("update %d %s", w.Code, w.Body.String())
	}
	var updated store.TodoTemplate
	_ = json.Unmarshal(w.Body.Bytes(), &updated)
	if updated.ID != original.ID || updated.CreatedAt != original.CreatedAt {
		t.Fatal("identity or creation time changed")
	}
	after, _ := st.ListTemplates()
	if len(after) != len(before) {
		t.Fatal("update inserted new template")
	}
	oldAfter, _ := st.ListTodos("2026-12-11")
	if len(oldAfter) != 1 || oldAfter[0].Title != oldTodos[0].Title || oldAfter[0].Status != "done" || oldAfter[0].ActionPayload != oldTodos[0].ActionPayload {
		t.Fatalf("already assigned tasks changed %+v", oldAfter)
	}
	w = customRequest(s, "POST", "/api/v1/todos/apply-template", fmt.Sprintf(`{"template_id":%d,"date":"2026-12-12"}`, original.ID), "parent")
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	newTodos, _ := st.ListTodos("2026-12-12")
	if len(newTodos) != 1 || newTodos[0].Title != item.Title || newTodos[0].ActionPayload != item.ActionPayload || newTodos[0].Status != "pending" {
		t.Fatalf("new apply %+v", newTodos)
	}
	for _, tc := range []struct {
		id     string
		status int
	}{{"999999", 404}, {"not-a-number", 400}, {"0", 400}, {"-1", 400}} {
		w := customRequest(s, "PUT", "/api/v1/admin/templates/"+tc.id, body, "parent")
		if w.Code != tc.status {
			t.Fatalf("id%s status%d %s", tc.id, w.Code, w.Body.String())
		}
	}
}
func TestTemplateStrictValidationForCreateAndUpdate(t *testing.T) {
	s, st := customServer(t)
	valid := validTemplateItem()
	created, err := st.CreateTemplate("fixture", json.RawMessage(`[]`))
	if err != nil {
		t.Fatal(err)
	}
	invalid := []string{`not-json`, `{}`, `{"name":"清单","items":null}`, `{"name":"清单","items":[]}`, `{"name":"清单","items":"bad"}`, `{"name":"清单","items":[null]}`, `{"name":"清单","items":[],"injected":true}`}
	invalid = append(invalid, templateJSON(t, "  ", []store.TemplateItem{valid}), templateJSON(t, strings.Repeat("字", 101), []store.TemplateItem{valid}), templateJSON(t, "清单", make([]store.TemplateItem, 51)))
	for _, change := range []func(*store.TemplateItem){func(i *store.TemplateItem) { i.Title = " " }, func(i *store.TemplateItem) { i.Title = strings.Repeat("字", 201) }, func(i *store.TemplateItem) { i.Subject = "physics" }, func(i *store.TemplateItem) { i.ActionType = "en_words" }, func(i *store.TemplateItem) { i.EstimatedMin = 0 }, func(i *store.TemplateItem) { i.EstimatedMin = 121 }, func(i *store.TemplateItem) { i.ActionPayload = "" }} {
		item := valid
		change(&item)
		invalid = append(invalid, templateJSON(t, "清单", []store.TemplateItem{item}))
	}
	for _, payload := range []string{`null`, `[]`, `"{}"`, `{}`, `{"list_id":-1}`, `{"list_id":null}`, `{"list_id":"1"}`, `{"list_id":1.5}`, `{"count":0}`, `{"count":31}`, `{"count":true}`, `{"minutes":0}`, `{"minutes":121}`, `{"minutes":null}`, `{"difficulty":"expert"}`, `{"difficulty":""}`, `{"difficulty":null}`, `{} {}`} {
		if payload == `{}` {
			continue
		}
		item := valid
		item.ActionPayload = payload
		invalid = append(invalid, templateJSON(t, "清单", []store.TemplateItem{item}))
	}
	good := templateJSON(t, "清单", []store.TemplateItem{valid})
	invalid = append(invalid, good+` {}`, strings.Repeat(" ", 1<<20)+good)
	for _, body := range invalid {
		for _, tc := range []struct{ method, path string }{{"POST", "/api/v1/admin/templates"}, {"PUT", fmt.Sprintf("/api/v1/admin/templates/%d", created.ID)}} {
			w := customRequest(s, tc.method, tc.path, body, "parent")
			if w.Code != 400 {
				t.Fatalf("invalid %s body%.120s status%d %s", tc.method, body, w.Code, w.Body.String())
			}
		}
	}
	for _, tc := range []struct{ subject, action, payload string }{{"general", "plain", `{}`}, {"general", "plain", `{"large_unknown":9007199254740993123456789,"nested":{"keep":[true,null,"教材"]}}`}, {"english", "english_words", `{"list_id":0,"extension":{"unknown":null}}`}, {"chinese", "chinese_dictation", `{"list_id":1,"school_grade":1,"semester":"second"}`}, {"math", "math_quiz", `{"count":30,"difficulty":"hard","unknown":"保留"}`}, {"focus", "focus_timer", `{"minutes":120,"legacy_focus":true}`}, {"music", "music", `{"playlist":"睡前故事","future":{"a":1}}`}} {
		item := valid
		item.Subject = tc.subject
		item.ActionType = tc.action
		item.ActionPayload = tc.payload
		w := customRequest(s, "PUT", fmt.Sprintf("/api/v1/admin/templates/%d", created.ID), templateJSON(t, "兼容模板", []store.TemplateItem{item}), "parent")
		if w.Code != 200 {
			t.Fatalf("valid legacy combination %+v: %d %s", tc, w.Code, w.Body.String())
		}
		saved, _ := st.GetTemplate(created.ID)
		var entries []store.TemplateItem
		_ = json.Unmarshal(saved.Items, &entries)
		if len(entries) != 1 || entries[0].ActionPayload != tc.payload {
			t.Fatalf("payload fields lost: %s", saved.Items)
		}
	}
}
func TestTextbookTemplatePreservesMetadataAndRechecksPublicationBeforeApply(t *testing.T) {
	s, st := textbookServer(t)
	book := createTextbookAPI(t, s, "second")
	confirmTextbookAPI(t, s, book)
	lesson := publishLessonAPI(t, s, book, createLessonAPI(t, s, book))
	payload := fmt.Sprintf(`{"list_id":%d,"school_grade":1,"semester":"second","textbook_id":%d,"lesson_id":%d,"source_extra":{"printed":"十二"}}`, lesson.WordListID, book.ID, lesson.ID)
	item := store.TemplateItem{Title: "教材听写", Subject: "chinese", ActionType: "chinese_dictation", ActionPayload: payload, EstimatedMin: 10}
	w := customRequest(s, "POST", "/api/v1/admin/templates", templateJSON(t, "教材模板", []store.TemplateItem{item}), "parent")
	if w.Code != 201 {
		t.Fatal(w.Body.String())
	}
	var template store.TodoTemplate
	_ = json.Unmarshal(w.Body.Bytes(), &template)
	w = customRequest(s, "PUT", fmt.Sprintf("/api/v1/admin/templates/%d", template.ID), templateJSON(t, "教材模板更名", []store.TemplateItem{item}), "parent")
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	saved, _ := st.GetTemplate(template.ID)
	var entries []store.TemplateItem
	_ = json.Unmarshal(saved.Items, &entries)
	if len(entries) != 1 || entries[0].ActionPayload != payload {
		t.Fatal("textbook metadata lost")
	}
	w = customRequest(s, "POST", "/api/v1/todos/apply-template", fmt.Sprintf(`{"template_id":%d,"date":"2026-12-13"}`, template.ID), "parent")
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	expected := lesson.Revision
	_, err := st.UpdateTextbookLesson(book.ID, lesson.ID, store.TextbookLesson{Title: "修订中", PageStart: 2, PageEnd: 3, Characters: []store.TextbookWord{{Word: "河"}}}, &expected)
	if err != nil {
		t.Fatal(err)
	}
	// The template may have ordinary tasks before an outdated textbook binding.
	// Preflight every binding before creating even the first task.
	mixed, _ := json.Marshal([]store.TemplateItem{validTemplateItem(), item})
	_, err = st.UpdateTemplate(template.ID, "含待复核教材", mixed)
	if err != nil {
		t.Fatal(err)
	}
	w = customRequest(s, "POST", "/api/v1/todos/apply-template", fmt.Sprintf(`{"template_id":%d,"date":"2026-12-14"}`, template.ID), "parent")
	if w.Code != 400 {
		t.Fatalf("unpublished textbook template dispatched: %d %s", w.Code, w.Body.String())
	}
	todos, _ := st.ListTodos("2026-12-14")
	if len(todos) != 0 {
		t.Fatal("invalid textbook template partially dispatched")
	}
	w = customRequest(s, "PUT", fmt.Sprintf("/api/v1/admin/templates/%d", template.ID), templateJSON(t, "不可绑定草稿", []store.TemplateItem{item}), "parent")
	if w.Code != 400 {
		t.Fatal("template accepted unpublished textbook binding")
	}
}
