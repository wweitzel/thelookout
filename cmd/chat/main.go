package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"sync"

	"github.com/gorilla/websocket"
)

type chatMessage struct {
	Name string `json:"name"`
	Text string `json:"text"`
}

const maxHistory = 100

var (
	upgrader = websocket.Upgrader{
		CheckOrigin: func(r *http.Request) bool { return true },
	}
	mu      sync.Mutex
	clients = make(map[*websocket.Conn]struct{})
	history []chatMessage
)

func mustJSON(v interface{}) []byte {
	b, _ := json.Marshal(v)
	return b
}

func broadcast(msg chatMessage) {
	mu.Lock()
	defer mu.Unlock()
	history = append(history, msg)
	if len(history) > maxHistory {
		history = append([]chatMessage(nil), history[len(history)-maxHistory:]...)
	}
	for conn := range clients {
		_ = conn.WriteMessage(websocket.TextMessage, mustJSON(msg))
	}
}

func chatHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" || r.URL.Path != "/ws" {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}

	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("upgrade error: %v", err)
		return
	}
	defer conn.Close()

	mu.Lock()
	clients[conn] = struct{}{}
	for _, msg := range history {
		_ = conn.WriteMessage(websocket.TextMessage, mustJSON(msg))
	}
	mu.Unlock()

	defer func() {
		mu.Lock()
		delete(clients, conn)
		mu.Unlock()
	}()

	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			return
		}
		var msg chatMessage
		if err := json.Unmarshal(data, &msg); err != nil {
			continue
		}
		broadcast(msg)
	}
}

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8182"
	}
	log.Printf("chat server listening on :%s", port)
	log.Fatal(http.ListenAndServe(":"+port, http.HandlerFunc(chatHandler)))
}
