package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"sync"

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
	conn  *websocket.Conn
	id    string
	color string
	state playerState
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

	// send welcome + existing players
	existing := make([]playerState, 0, len(clients))
	for _, other := range clients {
		if other.conn == conn {
			continue
		}
		existing = append(existing, other.state)
	}
	_ = conn.WriteMessage(websocket.TextMessage, mustJSON(map[string]interface{}{
		"type":    "welcome",
		"id":      id,
		"color":   color,
		"players": existing,
	}))

	// announce join to others
	joinMsg := mustJSON(map[string]interface{}{
		"type":   "join",
		"player": c.state,
	})
	for oc, other := range clients {
		if oc == conn {
			continue
		}
		_ = other.conn.WriteMessage(websocket.TextMessage, joinMsg)
	}
	mu.Unlock()

	defer func() {
		mu.Lock()
		delete(clients, conn)
		leave := mustJSON(map[string]interface{}{"type": "leave", "id": id})
		for _, other := range clients {
			_ = other.conn.WriteMessage(websocket.TextMessage, leave)
		}
		mu.Unlock()
		_ = conn.Close()
	}()

	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			return
		}
		var in inboundState
		if err := json.Unmarshal(data, &in); err != nil {
			continue
		}
		mu.Lock()
		c.state.X = in.X
		c.state.Y = in.Y
		c.state.Dir = in.Dir
		c.state.Step = in.Step
		c.state.Phase = in.Phase
		out := mustJSON(map[string]interface{}{
			"type":   "state",
			"player": c.state,
		})
		for oc, other := range clients {
			if oc == conn {
				continue
			}
			_ = other.conn.WriteMessage(websocket.TextMessage, out)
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
