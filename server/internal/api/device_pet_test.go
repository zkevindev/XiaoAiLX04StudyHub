package api

import (
	"encoding/json"
	"github.com/xiaoailx04/studyhub/internal/music"
	"reflect"
	"strings"
	"testing"
)

func TestDevicePetRequiresAuthAndRejectsOtherSettings(t *testing.T) {
	s, st := customServer(t)
	before, err := st.GetAllSettings()
	if err != nil {
		t.Fatal(err)
	}
	if w := customRequest(s, "PUT", "/api/v1/device/pet", `{"kind":"dog"}`, ""); w.Code != 401 {
		t.Fatalf("unauthenticated status %d", w.Code)
	}
	for _, body := range []string{`{}`, `null`, `[]`, `{"kind":"fox"}`, `{"kind":"CAT"}`, `{"kind":"dog","deepseek_api_key":"changed"}`, `{"kind":"dog","pet_kind":"bunny"}`, `{"kind":"dog"} {}`, `{"kind":1}`, strings.Repeat(" ", 513) + `{"kind":"dog"}`} {
		if w := customRequest(s, "PUT", "/api/v1/device/pet", body, "device"); w.Code != 400 {
			t.Fatalf("invalid body %q: %d", body[:min(len(body), 80)], w.Code)
		}
	}
	after, err := st.GetAllSettings()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, after) {
		t.Fatal("Rejected device changes must leave all settings untouched")
	}
}

func TestDevicePetPersistsOnlyCompanionAndAppearsInBootstrap(t *testing.T) {
	s, st := customServer(t)
	var err error
	s.music, err = music.NewLibrary(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	before, err := st.GetAllSettings()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ kind, auth string }{{"dog", "device"}, {"bunny", "parent"}, {"cat", "device"}, {"cat", "device"}} {
		w := customRequest(s, "PUT", "/api/v1/device/pet", `{"kind":"`+tc.kind+`"}`, tc.auth)
		if w.Code != 200 {
			t.Fatalf("set companion %s: %d %s", tc.kind, w.Code, w.Body.String())
		}
		var reply map[string]string
		if err := json.Unmarshal(w.Body.Bytes(), &reply); err != nil {
			t.Fatal(err)
		}
		if len(reply) != 1 || reply["pet_kind"] != tc.kind {
			t.Fatalf("unexpected reply: %+v", reply)
		}
		after, err := st.GetAllSettings()
		if err != nil {
			t.Fatal(err)
		}
		expected := make(map[string]string, len(before))
		for k, v := range before {
			expected[k] = v
		}
		expected["pet_kind"] = tc.kind
		if !reflect.DeepEqual(expected, after) {
			t.Fatal("Device companion change must only update pet_kind")
		}
		w = customRequest(s, "GET", "/api/v1/bootstrap", "", "device")
		var bootstrap struct {
			Kind string `json:"pet_kind"`
		}
		if w.Code != 200 {
			t.Fatalf("bootstrap: %d %s", w.Code, w.Body.String())
		}
		if err := json.Unmarshal(w.Body.Bytes(), &bootstrap); err != nil {
			t.Fatal(err)
		}
		if bootstrap.Kind != tc.kind {
			t.Fatalf("bootstrap returned stale companion %q", bootstrap.Kind)
		}
	}
}

func TestDevicePetSaveFailureCannotReportSuccess(t *testing.T) {
	s, st := customServer(t)
	st.Close()
	if w := customRequest(s, "PUT", "/api/v1/device/pet", `{"kind":"dog"}`, "device"); w.Code != 500 {
		t.Fatalf("closed store should fail save, status %d", w.Code)
	}
}
