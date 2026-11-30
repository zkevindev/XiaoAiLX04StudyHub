package api

import (
	"encoding/json"
	"io"
	"net/http"
)

// handleDevicePet persists the companion without exposing other parent settings.
func (s *Server) handleDevicePet(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Kind string `json:"kind"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 512))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&body); err != nil {
		writeError(w, 400, "JSON 格式错误")
		return
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		writeError(w, 400, "JSON 格式错误")
		return
	}
	if _, ok := petTTSVoice(body.Kind); !ok {
		writeError(w, 400, "请选择有效的学习伙伴")
		return
	}
	if err := s.store.SetSettings(map[string]string{"pet_kind": body.Kind}); err != nil {
		writeError(w, 500, "学习伙伴暂未保存，请稍后重试")
		return
	}
	s.hub.Broadcast(DeviceEvent{Type: "settings_updated", Data: map[string]string{"pet_kind": body.Kind}})
	writeJSON(w, 200, map[string]string{"pet_kind": body.Kind})
}
