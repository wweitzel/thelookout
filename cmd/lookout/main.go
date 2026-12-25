package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

type playerState struct {
	ID    string  `json:"id"`
	Color string  `json:"color"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	Dir   int     `json:"dir"`
	Step  int     `json:"step"`
	Phase string  `json:"phase"`
}

type inboundState struct {
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	Dir   int     `json:"dir"`
	Step  int     `json:"step"`
	Phase string  `json:"phase"`
}

type client struct {
	conn      *websocket.Conn
	id        string
	color     string
	state     playerState
	announced bool
}

var (
	upgrader = websocket.Upgrader{
		CheckOrigin: func(r *http.Request) bool { return true },
	}
	mu      sync.Mutex
	clients = make(map[*websocket.Conn]*client)
	colors  = []string{"#2f6f8f", "#d08a4a", "#7a5fa8", "#3f8f6a", "#c85a6a"}
	nextCol = 0
)

func randID() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func mustJSON(v interface{}) []byte {
	b, _ := json.Marshal(v)
	return b
}

func removeClientLocked(conn *websocket.Conn) *client {
	c, ok := clients[conn]
	if !ok {
		return nil
	}
	delete(clients, conn)
	_ = conn.Close()
	return c
}

func broadcastLocked(msg []byte, except *websocket.Conn) {
	for oc, other := range clients {
		if oc == except {
			continue
		}
		_ = other.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
		if err := other.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
			_ = oc.Close()
		}
	}
}

func wsHandler(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/ws" {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("upgrade: %v", err)
		return
	}

	conn.SetReadLimit(4096)
	_ = conn.SetReadDeadline(time.Now().Add(60 * time.Second))
	conn.SetPongHandler(func(string) error {
		_ = conn.SetReadDeadline(time.Now().Add(60 * time.Second))
		return nil
	})

	mu.Lock()
	id := randID()
	color := colors[nextCol%len(colors)]
	nextCol++
	c := &client{
		conn:  conn,
		id:    id,
		color: color,
		state: playerState{ID: id, Color: color, X: 7 * 16, Y: 35 * 16, Dir: 0, Step: 0, Phase: "play"},
	}
	clients[conn] = c

	// send welcome + existing players (only announced ones)
	existing := make([]playerState, 0, len(clients))
	for _, other := range clients {
		if other.conn == conn || !other.announced {
			continue
		}
		existing = append(existing, other.state)
	}
	_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	_ = conn.WriteMessage(websocket.TextMessage, mustJSON(map[string]interface{}{
		"type":    "welcome",
		"id":      id,
		"color":   color,
		"players": existing,
	}))
	mu.Unlock()

	// ping to keep connection alive / detect dead clients
	done := make(chan struct{})
	go func() {
		ticker := time.NewTicker(20 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				mu.Lock()
				_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
				err := conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(10*time.Second))
				mu.Unlock()
				if err != nil {
					_ = conn.Close()
					return
				}
			case <-done:
				return
			}
		}
	}()

	defer func() {
		close(done)
		mu.Lock()
		removed := removeClientLocked(conn)
		if removed != nil && removed.announced {
			leave := mustJSON(map[string]interface{}{"type": "leave", "id": removed.id})
			broadcastLocked(leave, nil)
		}
		mu.Unlock()
	}()

	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			return
		}
		_ = conn.SetReadDeadline(time.Now().Add(60 * time.Second))
		var in inboundState
		if err := json.Unmarshal(data, &in); err != nil {
			continue
		}
		mu.Lock()
		if cur, ok := clients[conn]; ok {
			cur.state.X = in.X
			cur.state.Y = in.Y
			cur.state.Dir = in.Dir
			cur.state.Step = in.Step
			cur.state.Phase = in.Phase
			if !cur.announced {
				cur.announced = true
				joinMsg := mustJSON(map[string]interface{}{
					"type":   "join",
					"player": cur.state,
				})
				broadcastLocked(joinMsg, conn)
			} else {
				out := mustJSON(map[string]interface{}{
					"type":   "state",
					"player": cur.state,
				})
				broadcastLocked(out, conn)
			}
		}
		mu.Unlock()
	}
}

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8183"
	}
	log.Printf("lookout server listening on :%s", port)
	log.Fatal(http.ListenAndServe(":"+port, http.HandlerFunc(wsHandler)))
}
