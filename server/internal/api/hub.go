package api

import (
	"encoding/json"
	"log"
	"sync"

	"github.com/gorilla/websocket"
)

type DeviceEvent struct {
	Type    string `json:"type"` // todo_created | todo_updated | todo_deleted | settings_updated | music_updated | parent_message | play_story
	Message string `json:"message,omitempty"`
	TTSURL  string `json:"tts_url,omitempty"`
	Data    any    `json:"data,omitempty"`
}

type Hub struct {
	mu      sync.RWMutex
	clients map[*websocket.Conn]string // conn -> device_id
}

func NewHub() *Hub {
	return &Hub{clients: make(map[*websocket.Conn]string)}
}

func (h *Hub) Add(c *websocket.Conn) {
	h.AddDevice(c, "")
}

func (h *Hub) AddDevice(c *websocket.Conn, deviceID string) {
	h.mu.Lock()
	h.clients[c] = deviceID
	h.mu.Unlock()
}

func (h *Hub) Remove(c *websocket.Conn) {
	h.mu.Lock()
	delete(h.clients, c)
	h.mu.Unlock()
	_ = c.Close()
}

func (h *Hub) Count() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.clients)
}

func (h *Hub) OnlineDeviceIDs() map[string]bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	out := make(map[string]bool, len(h.clients))
	for _, id := range h.clients {
		if id != "" {
			out[id] = true
		}
	}
	return out
}

func (h *Hub) SendToDevice(deviceID string, ev DeviceEvent) bool {
	if deviceID == "" {
		return false
	}
	payload, err := json.Marshal(ev)
	if err != nil {
		return false
	}
	h.mu.RLock()
	var targets []*websocket.Conn
	for c, id := range h.clients {
		if id == deviceID {
			targets = append(targets, c)
		}
	}
	h.mu.RUnlock()

	sent := false
	for _, c := range targets {
		if err := c.WriteMessage(websocket.TextMessage, payload); err != nil {
			log.Printf("ws direct send failed (%s): %v", deviceID, err)
			h.Remove(c)
		} else {
			sent = true
		}
	}
	return sent
}

func (h *Hub) Broadcast(ev DeviceEvent) {
	payload, err := json.Marshal(ev)
	if err != nil {
		return
	}
	h.mu.RLock()
	conns := make([]*websocket.Conn, 0, len(h.clients))
	for c := range h.clients {
		conns = append(conns, c)
	}
	h.mu.RUnlock()

	for _, c := range conns {
		if err := c.WriteMessage(websocket.TextMessage, payload); err != nil {
			log.Printf("ws broadcast failed: %v", err)
			h.Remove(c)
		}
	}
}
