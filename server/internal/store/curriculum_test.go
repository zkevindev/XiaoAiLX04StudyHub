package store

import (
	"database/sql"
	"github.com/xiaoailx04/studyhub/internal/curriculum"
	"path/filepath"
	"testing"
)

func TestLegacyCurriculumMigrationPreservesCustomContent(t *testing.T) {
	dir := t.TempDir()
	db, err := sql.Open("sqlite", filepath.Join(dir, "studyhub.db"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`CREATE TABLE settings(key TEXT PRIMARY KEY,value TEXT NOT NULL,updated_at DATETIME DEFAULT CURRENT_TIMESTAMP);
 INSERT INTO settings(key,value)VALUES('grade_level','primary_low'),('grade_label','小学一年级');
 CREATE TABLE word_lists(id INTEGER PRIMARY KEY AUTOINCREMENT,subject TEXT NOT NULL,title TEXT NOT NULL,grade_level TEXT NOT NULL,items_json TEXT NOT NULL,is_active INTEGER NOT NULL DEFAULT 1,created_at DATETIME DEFAULT CURRENT_TIMESTAMP);
 INSERT INTO word_lists(subject,title,grade_level,items_json,is_active)VALUES('chinese','家长原始词表','primary_low','[{"word":"原始内容"}]',0);
 CREATE TABLE poems(id INTEGER PRIMARY KEY AUTOINCREMENT,title TEXT NOT NULL,author TEXT NOT NULL DEFAULT '',grade_level TEXT NOT NULL DEFAULT 'primary_low',content TEXT NOT NULL,created_at DATETIME DEFAULT CURRENT_TIMESTAMP);
 INSERT INTO poems(title,grade_level,content)VALUES('家长原始诗','primary_low','保留原文');
 CREATE TABLE mistakes(id INTEGER PRIMARY KEY AUTOINCREMENT,subject TEXT NOT NULL,grade_level TEXT NOT NULL,question TEXT NOT NULL,user_answer TEXT DEFAULT '',correct_answer TEXT DEFAULT '',ai_hint TEXT DEFAULT '',reviewed INTEGER NOT NULL DEFAULT 0,created_at DATETIME DEFAULT CURRENT_TIMESTAMP);
 INSERT INTO mistakes(subject,grade_level,question)VALUES('math','primary_low','旧错题');`)
	if err != nil {
		t.Fatal(err)
	}
	_ = db.Close()
	st, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if st.GetSetting("school_grade") != "1" || st.GetSetting("semester") != "first" || st.GetSetting("grade_label") != "一年级" {
		t.Fatal("legacy year not migrated")
	}
	wl, err := st.GetWordList(1)
	if err != nil || wl.Title != "家长原始词表" || wl.IsActive || wl.SchoolGrade != -1 || wl.Semester != "all" || !wl.LegacyUnclassified || string(wl.Items) != `[{"word":"原始内容"}]` {
		t.Fatalf("word list modified: %+v err=%v", wl, err)
	}
	poem, err := st.GetPoem(1)
	if err != nil || poem.Content != "保留原文" || poem.SchoolGrade != -1 || !poem.LegacyUnclassified {
		t.Fatalf("poem modified %+v %v", poem, err)
	}
	p, _ := curriculum.NewProfile(1, "first")
	lists, err := st.ListWordListsForProfile("chinese", p)
	if err != nil || len(lists) != 0 {
		t.Fatalf("legacy list used by default: %+v", lists)
	}
	mistakes, err := st.ListUnreviewedMistakesForProfile(p, 30)
	if err != nil || len(mistakes) != 1 || !mistakes[0].LegacyUnclassified {
		t.Fatalf("legacy mistakes %+v %v", mistakes, err)
	}
	if err := st.MigrateCurriculumProfiles(); err != nil {
		t.Fatal("non-idempotent migration", err)
	}
}
