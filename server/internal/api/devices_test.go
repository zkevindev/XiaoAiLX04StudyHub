package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/xiaoailx04/studyhub/internal/music"
)

func TestMultiDeviceRegistryOnlineStatusRenameAndPing(t *testing.T) {
	s, _ := customServer(t)
	var err error
	s.music, err = music.NewLibrary(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()

	// 1. Register two distinct devices via bootstrap headers
	req1, _ := http.NewRequest("GET", ts.URL+"/api/v1/bootstrap", nil)
	req1.Header.Set("X-Device-Token", s.cfg.DeviceToken)
	req1.Header.Set("X-Device-Id", "lx04-study-desk-1")
	req1.Header.Set("X-Device-Model", "Xiaomi LX04")
	req1.Header.Set("X-Device-Android", "8.1.0")
	req1.Header.Set("X-Device-App-Version", "1.13.0")
	req1.Header.Set("X-Device-App-Code", "18")
	req1.Header.Set("X-Device-Local-Ip", "192.168.20.57")
	req1.Header.Set("X-Device-Screen", "800x480")
	req1.Header.Set("X-Device-Page", "home")
	req1.Header.Set("X-Device-Pet", "cat")
	resp1, err := http.DefaultClient.Do(req1)
	if err != nil || resp1.StatusCode != 200 {
		t.Fatalf("bootstrap device 1 failed: %v", err)
	}
	resp1.Body.Close()

	// Connect device 2 over WebSocket so it is live-online
	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") +
		"/api/v1/ws/device?token=" + s.cfg.DeviceToken +
		"&device_id=lx04-bedroom-2&model=Xiaomi+LX04&app_ver=1.13.0&app_code=18&local_ip=192.168.20.88"
	wsConn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("ws dial device 2 failed: %v", err)
	}
	defer wsConn.Close()
	for deadline := time.Now().Add(time.Second); time.Now().Before(deadline) && s.hub.Count() == 0; {
		time.Sleep(5 * time.Millisecond)
	}

	// 2. Admin lists devices: device 2 online first, device 1 offline second
	wList := customRequest(s, "GET", "/api/v1/admin/devices", "", "parent")
	if wList.Code != 200 {
		t.Fatalf("list devices status=%d body=%s", wList.Code, wList.Body.String())
	}
	var listResp struct {
		Items       []DeviceStatusDTO `json:"items"`
		OnlineCount int               `json:"online_count"`
		TotalCount  int               `json:"total_count"`
	}
	if err := json.Unmarshal(wList.Body.Bytes(), &listResp); err != nil {
		t.Fatal(err)
	}
	if listResp.TotalCount != 2 || listResp.OnlineCount != 1 {
		t.Fatalf("unexpected counts: total=%d online=%d", listResp.TotalCount, listResp.OnlineCount)
	}
	if listResp.Items[0].DeviceID != "lx04-bedroom-2" || !listResp.Items[0].Online {
		t.Fatalf("expected online device first, got %+v", listResp.Items[0])
	}

	// 3. Rename device 2 and ping it directly over WebSocket
	wRename := customRequest(s, "PATCH", "/api/v1/admin/devices/lx04-bedroom-2", `{"name":"卧室小爱"}`, "parent")
	if wRename.Code != 200 || !strings.Contains(wRename.Body.String(), "卧室小爱") {
		t.Fatalf("rename failed: %d %s", wRename.Code, wRename.Body.String())
	}
	wPing := customRequest(s, "POST", "/api/v1/admin/devices/lx04-bedroom-2/ping", "", "parent")
	if wPing.Code != 200 {
		t.Fatalf("ping online device failed: %d %s", wPing.Code, wPing.Body.String())
	}
	_, msgBytes, err := wsConn.ReadMessage()
	if err != nil || !strings.Contains(string(msgBytes), "卧室小爱") {
		t.Fatalf("expected direct ping message on ws, got err=%v msg=%s", err, string(msgBytes))
	}

	// 4. Cannot delete online device (409), can delete offline device (200)
	if wDelOnline := customRequest(s, "DELETE", "/api/v1/admin/devices/lx04-bedroom-2", "", "parent"); wDelOnline.Code != 409 {
		t.Fatalf("expected 409 deleting online device, got %d", wDelOnline.Code)
	}
	if wDelOffline := customRequest(s, "DELETE", "/api/v1/admin/devices/lx04-study-desk-1", "", "parent"); wDelOffline.Code != 200 {
		t.Fatalf("expected 200 deleting offline device, got %d", wDelOffline.Code)
	}

	// 5. Bot endpoint also reports device list
	if err := s.store.SetSettings(map[string]string{"bot_api_key": testBotToken}); err != nil {
		t.Fatal(err)
	}
	wBot := customRequest(s, "GET", "/api/v1/bot/devices", "", "bot")
	if wBot.Code != 200 || !strings.Contains(wBot.Body.String(), "卧室小爱") {
		t.Fatalf("bot devices failed: %d %s", wBot.Code, wBot.Body.String())
	}

	// 6. Targeted parent message + remote volume control + diagnostics upload/read
	wMsg := customRequest(s, "POST", "/api/v1/admin/messages", `{"sender":"妈妈","content":"该睡觉啦","device_id":"lx04-bedroom-2"}`, "parent")
	if wMsg.Code != 201 {
		t.Fatalf("targeted message failed: %d %s", wMsg.Code, wMsg.Body.String())
	}
	_, msgBytes, err = wsConn.ReadMessage()
	if err != nil || !strings.Contains(string(msgBytes), "该睡觉啦") {
		t.Fatalf("expected targeted message on ws, got err=%v msg=%s", err, string(msgBytes))
	}

	wCtrl := customRequest(s, "POST", "/api/v1/admin/devices/lx04-bedroom-2/control", `{"action":"volume","volume":45}`, "parent")
	if wCtrl.Code != 200 {
		t.Fatalf("remote volume control failed: %d %s", wCtrl.Code, wCtrl.Body.String())
	}
	_, ctrlBytes, err := wsConn.ReadMessage()
	if err != nil || !strings.Contains(string(ctrlBytes), `"volume":45`) {
		t.Fatalf("expected volume control event on ws, got err=%v msg=%s", err, string(ctrlBytes))
	}

	wDiagPost := customRequest(s, "POST", "/api/v1/device/diagnostics", `{"device_id":"lx04-bedroom-2","report":"[INFO] ws reconnected ok"}`, "device")
	if wDiagPost.Code != 200 {
		t.Fatalf("upload diagnostics failed: %d %s", wDiagPost.Code, wDiagPost.Body.String())
	}
	wDiagGet := customRequest(s, "GET", "/api/v1/admin/devices/lx04-bedroom-2/diagnostics", "", "parent")
	if wDiagGet.Code != 200 || !strings.Contains(wDiagGet.Body.String(), "ws reconnected ok") {
		t.Fatalf("read diagnostics failed: %d %s", wDiagGet.Code, wDiagGet.Body.String())
	}
}
