package store

import (
	"encoding/json"
)

func (s *Store) GetTemplate(id int64) (TodoTemplate, error) {
	var item TodoTemplate
	var raw string
	err := s.db.QueryRow(`SELECT id,name,items_json,created_at FROM todo_templates WHERE id=?`, id).Scan(&item.ID, &item.Name, &raw, &item.CreatedAt)
	if err != nil {
		return item, err
	}
	item.Items = json.RawMessage(raw)
	return item, nil
}

// UpdateTemplate replaces only the reusable definition. It preserves identity,
// creation time and every previously dispatched todo, including its status.
func (s *Store) UpdateTemplate(id int64, name string, items json.RawMessage) (TodoTemplate, error) {
	var item TodoTemplate
	var raw string
	err := s.db.QueryRow(`UPDATE todo_templates SET name=?,items_json=? WHERE id=? RETURNING id,name,items_json,created_at`, name, string(items), id).Scan(&item.ID, &item.Name, &raw, &item.CreatedAt)
	if err != nil {
		return item, err
	}
	item.Items = json.RawMessage(raw)
	return item, nil
}
