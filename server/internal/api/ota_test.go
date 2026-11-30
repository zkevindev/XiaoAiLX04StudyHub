package api

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/xiaoailx04/studyhub/internal/config"
	"github.com/xiaoailx04/studyhub/internal/store"
)

func newOtaServer(t *testing.T) (*Server, *store.Store, string) {
	t.Helper()
	dataDir := t.TempDir()
	st, err := store.Open(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	s := NewServer(config.Config{DataDir: dataDir, AdminPassword: "ota-parent", DeviceToken: "ota-device"}, st, nil, nil, nil, nil)
	return s, st, dataDir
}

func otaRequest(s *Server, method, path string, body io.Reader, contentType, auth, deviceID string, headers map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, body)
	if contentType != "" {
		r.Header.Set("Content-Type", contentType)
	}
	if auth == "parent" {
		r.AddCookie(&http.Cookie{Name: "studyhub_admin", Value: s.adminSessionToken()})
	} else if auth == "device" {
		r.Header.Set("X-Device-Token", s.cfg.DeviceToken)
	}
	if deviceID != "" {
		r.Header.Set("X-Device-Id", deviceID)
	}
	for key, value := range headers {
		r.Header.Set(key, value)
	}
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	return w
}

func uploadOta(t *testing.T, s *Server, code int, name, channel string, payload []byte) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	_ = writer.WriteField("version_code", strconv.Itoa(code))
	_ = writer.WriteField("version_name", name)
	_ = writer.WriteField("channel", channel)
	_ = writer.WriteField("notes", "release "+name)
	part, err := writer.CreateFormFile("file", "update.apk")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write(payload)
	_ = writer.Close()
	return otaRequest(s, "POST", "/api/v1/admin/ota/upload", &body, writer.FormDataContentType(), "parent", "", nil)
}

func otaJSON(t *testing.T, w *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatalf("invalid JSON %d: %v %s", w.Code, err, w.Body.String())
	}
	return out
}

func TestOtaUploadCanOutlastServerReadTimeout(t *testing.T) {
	s, _, _ := newOtaServer(t)
	arrived := make(chan struct{})
	handler := s.Handler()
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(arrived)
		handler.ServeHTTP(w, r)
	}))
	server.Config.ReadTimeout = 250 * time.Millisecond
	server.Start()
	t.Cleanup(server.Close)

	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	if err := form.WriteField("version_code", "31"); err != nil {
		t.Fatal(err)
	}
	if err := form.WriteField("version_name", "1.17.6"); err != nil {
		t.Fatal(err)
	}
	file, err := form.CreateFormFile("file", "update.apk")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write([]byte("slow APK upload")); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}

	reader, writer := io.Pipe()
	defer reader.Close()
	go func() {
		defer writer.Close()
		<-arrived
		time.Sleep(600 * time.Millisecond)
		_, _ = writer.Write(body.Bytes())
	}()
	req, err := http.NewRequest(http.MethodPost, server.URL+"/api/v1/admin/ota/upload", reader)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", form.FormDataContentType())
	req.Header.Set("Expect", "100-continue")
	req.ContentLength = int64(body.Len())
	req.AddCookie(&http.Cookie{Name: "studyhub_admin", Value: s.adminSessionToken()})
	client := server.Client()
	client.Timeout = 4 * time.Second
	response, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusCreated {
		message, _ := io.ReadAll(response.Body)
		t.Fatalf("slow upload returned %d: %s", response.StatusCode, message)
	}
}

func TestOtaReleaseChannelsHistoryRollbackAndRange(t *testing.T) {
	s, st, _ := newOtaServer(t)
	if w := uploadOta(t, s, 2, "1.1.0", "stable", []byte("stable-two")); w.Code != 201 {
		t.Fatalf("stable upload: %d %s", w.Code, w.Body.String())
	}
	if w := uploadOta(t, s, 3, "1.2.0-test", "test", []byte("test-three")); w.Code != 201 {
		t.Fatalf("test upload: %d %s", w.Code, w.Body.String())
	}
	for _, tc := range []struct {
		deviceID string
		wantCode float64
	}{
		{"stable-device", 2}, {"candidate-device", 2},
	} {
		w := otaRequest(s, "GET", "/api/v1/ota/latest", nil, "", "device", tc.deviceID, nil)
		if got := otaJSON(t, w)["version_code"]; got != tc.wantCode {
			t.Fatalf("%s initial release: got %v want %v (%s)", tc.deviceID, got, tc.wantCode, w.Body.String())
		}
	}
	w := otaRequest(s, "PATCH", "/api/v1/admin/devices/candidate-device/ota-channel", strings.NewReader(`{"channel":"test"}`), "application/json", "parent", "", nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"ota_channel":"test"`) {
		t.Fatalf("set test channel: %d %s", w.Code, w.Body.String())
	}
	w = otaRequest(s, "GET", "/api/v1/ota/latest", nil, "", "device", "candidate-device", nil)
	if got := otaJSON(t, w)["version_code"]; got != float64(3) {
		t.Fatalf("test device did not receive test release: %s", w.Body.String())
	}
	w = otaRequest(s, "GET", "/api/v1/ota/latest", nil, "", "device", "stable-device", nil)
	if got := otaJSON(t, w)["version_code"]; got != float64(2) {
		t.Fatalf("stable device was exposed to test release: %s", w.Body.String())
	}

	w = otaRequest(s, "GET", "/api/v1/ota/download", nil, "", "device", "candidate-device", map[string]string{"Range": "bytes=3-"})
	if w.Code != 206 || w.Body.String() != "t-three" || !strings.HasPrefix(w.Header().Get("Content-Range"), "bytes 3-") {
		t.Fatalf("resumed test download: %d %q headers=%v", w.Code, w.Body.String(), w.Header())
	}
	w = otaRequest(s, "GET", "/api/v1/ota/download", nil, "", "device", "stable-device", map[string]string{"Range": "bytes=2-"})
	if w.Code != 206 || w.Body.String() != "able-two" {
		t.Fatalf("resumed stable download: %d %q", w.Code, w.Body.String())
	}

	if w := uploadOta(t, s, 4, "1.3.0", "stable", []byte("stable-four")); w.Code != 201 {
		t.Fatalf("second stable upload: %d %s", w.Code, w.Body.String())
	}
	w = otaRequest(s, "POST", "/api/v1/admin/ota/promote", strings.NewReader(`{"channel":"stable","version_code":2}`), "application/json", "parent", "", nil)
	if w.Code != 200 {
		t.Fatalf("rollback: %d %s", w.Code, w.Body.String())
	}
	w = otaRequest(s, "GET", "/api/v1/ota/latest", nil, "", "device", "stable-device", nil)
	if got := otaJSON(t, w)["version_code"]; got != float64(2) {
		t.Fatalf("stable rollback failed: %s", w.Body.String())
	}
	w = otaRequest(s, "GET", "/api/v1/ota/latest", nil, "", "device", "candidate-device", nil)
	if got := otaJSON(t, w)["version_code"]; got != float64(3) {
		t.Fatalf("stable rollback changed test channel: %s", w.Body.String())
	}
	w = otaRequest(s, "GET", "/api/v1/admin/ota/releases", nil, "", "parent", "", nil)
	history := otaJSON(t, w)
	if history["count"] != float64(3) {
		t.Fatalf("release history incomplete: %s", w.Body.String())
	}
	if w := uploadOta(t, s, 4, "1.3.0", "stable", []byte("different-four")); w.Code != 409 {
		t.Fatalf("same code with different APK accepted: %d %s", w.Code, w.Body.String())
	}

	statusBody := `{"status":"downloading","progress":45,"target_code":3,"message":"下载中"}`
	w = otaRequest(s, "POST", "/api/v1/ota/status", strings.NewReader(statusBody), "application/json", "device", "candidate-device", nil)
	if w.Code != 200 {
		t.Fatalf("report status: %d %s", w.Code, w.Body.String())
	}
	device, err := st.GetDevice("candidate-device")
	if err != nil || device.OTAStatus != "downloading" || device.OTAProgress != 45 || device.OTATargetCode != 3 {
		t.Fatalf("stored OTA progress: %+v, %v", device, err)
	}
	w = otaRequest(s, "POST", "/api/v1/ota/status", strings.NewReader(`{"status":"success","progress":0,"target_code":3}`), "application/json", "device", "candidate-device", nil)
	device, _ = st.GetDevice("candidate-device")
	if w.Code != 200 || device.OTAStatus != "success" || device.OTAProgress != 100 {
		t.Fatalf("success status not normalized: %d %+v", w.Code, device)
	}
	w = otaRequest(s, "POST", "/api/v1/ota/status", strings.NewReader(`{"status":"invalid","target_code":3}`), "application/json", "device", "candidate-device", nil)
	if w.Code != 400 {
		t.Fatalf("invalid OTA status accepted: %d", w.Code)
	}
}

func TestOtaLegacyLatestSurvivesNewPublishAndRollback(t *testing.T) {
	dataDir := t.TempDir()
	otaDir := filepath.Join(dataDir, "ota")
	if err := os.MkdirAll(otaDir, 0o755); err != nil {
		t.Fatal(err)
	}
	legacy := []byte("legacy-seven")
	sum := sha256.Sum256(legacy)
	if err := os.WriteFile(filepath.Join(otaDir, "latest.apk"), legacy, 0o644); err != nil {
		t.Fatal(err)
	}
	meta := fmt.Sprintf(`{"version_code":7,"version_name":"1.6.0","sha256":"%s","size_bytes":%d,"updated_at":"2026-01-01 10:00","download_url":"/api/v1/ota/download"}`, hex.EncodeToString(sum[:]), len(legacy))
	if err := os.WriteFile(filepath.Join(otaDir, "meta.json"), []byte(meta), 0o644); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	s := NewServer(config.Config{DataDir: dataDir, AdminPassword: "ota-parent", DeviceToken: "ota-device"}, st, nil, nil, nil, nil)
	if w := uploadOta(t, s, 8, "1.7.0", "stable", []byte("new-eight")); w.Code != 201 {
		t.Fatalf("new release after legacy import: %d %s", w.Code, w.Body.String())
	}
	if raw, err := os.ReadFile(s.otaReleaseAPK(7)); err != nil || !bytes.Equal(raw, legacy) {
		t.Fatalf("legacy APK not archived: %q %v", raw, err)
	}
	w := otaRequest(s, "POST", "/api/v1/admin/ota/promote", strings.NewReader(`{"channel":"stable","version_code":7}`), "application/json", "parent", "", nil)
	if w.Code != 200 {
		t.Fatalf("legacy rollback: %d %s", w.Code, w.Body.String())
	}
	raw, err := os.ReadFile(filepath.Join(otaDir, "latest.apk"))
	if err != nil || !bytes.Equal(raw, legacy) {
		t.Fatalf("legacy latest not restored: %q %v", raw, err)
	}
}
