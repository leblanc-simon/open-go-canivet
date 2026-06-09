package http

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"
)

type WSMessage struct {
	Type    string `json:"type"`
	Payload any    `json:"payload,omitempty"`
}

type wsClient struct {
	send chan WSMessage
}

// Hub — multiplexage par event_id. Le même event_id est utilisé pour /ws/events/:id
// et pour /ws/public/:token (après résolution du token en event_id côté handler).
type Hub struct {
	mu    sync.RWMutex
	rooms map[string]map[*wsClient]struct{}
}

func NewHub() *Hub {
	return &Hub{rooms: map[string]map[*wsClient]struct{}{}}
}

func (h *Hub) add(eventID string, c *wsClient) {
	h.mu.Lock()
	defer h.mu.Unlock()
	room := h.rooms[eventID]
	if room == nil {
		room = map[*wsClient]struct{}{}
		h.rooms[eventID] = room
	}
	room[c] = struct{}{}
}

func (h *Hub) remove(eventID string, c *wsClient) {
	h.mu.Lock()
	defer h.mu.Unlock()
	room, ok := h.rooms[eventID]
	if !ok {
		return
	}
	delete(room, c)
	if len(room) == 0 {
		delete(h.rooms, eventID)
	}
}

// Broadcast envoie msg à tous les clients connectés à eventID. Drop-if-slow pour
// qu'un client lent ne bloque pas les autres.
func (h *Hub) Broadcast(eventID string, msg WSMessage) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for c := range h.rooms[eventID] {
		select {
		case c.send <- msg:
		default:
			// file pleine : on abandonne pour ce client
		}
	}
}

// BroadcastAll — envoyé sur toutes les rooms (utilisé quand un référentiel
// global ou une règle métier change, car tous les rapports sont potentiellement
// invalidés).
func (h *Hub) BroadcastAll(msg WSMessage) {
	h.mu.RLock()
	rooms := make([]string, 0, len(h.rooms))
	for id := range h.rooms {
		rooms = append(rooms, id)
	}
	h.mu.RUnlock()
	for _, id := range rooms {
		h.Broadcast(id, msg)
	}
}

// ServeWS accepte une connexion WebSocket. eventID est déjà résolu (soit depuis
// l'URL /ws/events/:id, soit via le token public).
func (h *Hub) ServeWS(w http.ResponseWriter, r *http.Request, eventID string) {
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		InsecureSkipVerify: true, // pas d'auth v1 — on tolère tout Origin
	})
	if err != nil {
		log.Printf("ws accept: %v", err)
		return
	}
	defer conn.Close(websocket.StatusInternalError, "closing")

	client := &wsClient{send: make(chan WSMessage, 16)}
	h.add(eventID, client)
	defer h.remove(eventID, client)

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	// reader : sert surtout à détecter la déconnexion et les ping
	go func() {
		defer cancel()
		for {
			_, data, err := conn.Read(ctx)
			if err != nil {
				return
			}
			var in WSMessage
			if err := json.Unmarshal(data, &in); err == nil && in.Type == "ping" {
				select {
				case client.send <- WSMessage{Type: "pong"}:
				default:
				}
			}
		}
	}()

	// writer : envoie en temps réel + ping périodique pour maintenir la connexion.
	ticker := time.NewTicker(25 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			conn.Close(websocket.StatusNormalClosure, "")
			return
		case msg := <-client.send:
			writeCtx, cancelW := context.WithTimeout(ctx, 10*time.Second)
			buf, _ := json.Marshal(msg)
			err := conn.Write(writeCtx, websocket.MessageText, buf)
			cancelW()
			if err != nil {
				return
			}
		case <-ticker.C:
			if err := conn.Ping(ctx); err != nil {
				return
			}
		}
	}
}
