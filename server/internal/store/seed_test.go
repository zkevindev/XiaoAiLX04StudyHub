package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestNewDatabaseExamplesDoNotReturnAfterClearingAndReopening(t *testing.T) {
	for _, precreateEmpty := range []bool{false, true} {
		name := "missing-database"
		if precreateEmpty {
			name = "zero-byte-database"
		}
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if precreateEmpty {
				if err := os.WriteFile(filepath.Join(dir, "studyhub.db"), nil, 0600); err != nil {
					t.Fatal(err)
				}
			}
			s, err := Open(dir)
			if err != nil {
				t.Fatal(err)
			}
			today := time.Now().Format("2006-01-02")
			todos, err := s.ListTodos(today)
			if err != nil || len(todos) != 4 {
				t.Fatalf("first open should keep four examples: %+v %v", todos, err)
			}
			templates, err := s.ListTemplates()
			if err != nil || len(templates) == 0 {
				t.Fatal("missing default template", err)
			}
			for _, todo := range todos {
				if err := s.DeleteTodo(todo.ID); err != nil {
					t.Fatal(err)
				}
			}
			if err = s.SetSettings(map[string]string{"wake_word": "保留家长设置"}); err != nil {
				t.Fatal(err)
			}
			if err = s.Close(); err != nil {
				t.Fatal(err)
			}
			for attempt := 0; attempt < 2; attempt++ {
				s, err = Open(dir)
				if err != nil {
					t.Fatal(err)
				}
				todos, err = s.ListTodos(today)
				if err != nil || len(todos) != 0 {
					t.Fatalf("reopen %d recreated intentionally cleared tasks: %+v %v", attempt, todos, err)
				}
				current, err := s.ListTemplates()
				if err != nil || len(current) != len(templates) || current[0].ID != templates[0].ID || current[0].CreatedAt != templates[0].CreatedAt || string(current[0].Items) != string(templates[0].Items) {
					t.Fatalf("template defaults changed: %+v %v", current, err)
				}
				if s.GetSetting("wake_word") != "保留家长设置" {
					t.Fatal("family settings changed")
				}
				if err = s.Close(); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

func TestExistingDatabaseWithPreviousDayTasksDoesNotAutoApplyEditedTemplate(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	today := time.Now().Format("2006-01-02")
	yesterday := time.Now().AddDate(0, 0, -1).Format("2006-01-02")
	original, err := s.ListTodos(today)
	if err != nil || len(original) != 4 {
		t.Fatal("missing initial examples", err)
	}
	// Model opening the same database on the next day: history exists, today is empty.
	if _, err = s.db.Exec(`UPDATE todos SET task_date=? WHERE task_date=?`, yesterday, today); err != nil {
		t.Fatal(err)
	}
	template, err := s.GetTemplate(1)
	if err != nil {
		t.Fatal(err)
	}
	edited := json.RawMessage(`[{"title":"必须由家长明确套用的新任务","subject":"general","action_type":"plain","action_payload":"{}","estimated_min":15}]`)
	template, err = s.UpdateTemplate(template.ID, "家长已编辑的模板", edited)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	current, err := s.ListTodos(today)
	if err != nil || len(current) != 0 {
		t.Fatalf("existing database dispatched a new day automatically: %+v %v", current, err)
	}
	history, err := s.ListTodos(yesterday)
	if err != nil || len(history) != len(original) {
		t.Fatalf("historical tasks changed: %+v %v", history, err)
	}
	for i, item := range history {
		if item.ID != original[i].ID || item.Title != original[i].Title {
			t.Fatalf("historical task rewritten %+v", item)
		}
	}
	saved, err := s.GetTemplate(template.ID)
	if err != nil || saved.Name != template.Name || string(saved.Items) != string(edited) || saved.CreatedAt != template.CreatedAt {
		t.Fatalf("edited template changed: %+v %v", saved, err)
	}
}
