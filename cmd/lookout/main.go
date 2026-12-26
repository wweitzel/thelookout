package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log"
	"math"
	mathrand "math/rand"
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
	Color string  `json:"color"`
}

type client struct {
	conn      *websocket.Conn
	id        string
	color     string
	state     playerState
	announced bool
}

type bearState struct {
	Active bool    `json:"active"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Dir    int     `json:"dir"`
	Moving bool    `json:"moving"`
}

const (
	tileSize = 16
	mapCols  = 15
	mapRows  = 38
)

var lookoutMap = [][]int{
	{9, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9},
	{9, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9},
	{9, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9},
	{2, 2, 2, 2, 2, 2, 9, 9, 9, 9, 9, 9, 9, 9, 9},
	{2, 2, 3, 3, 3, 3, 9, 9, 9, 9, 9, 9, 9, 9, 9},
	{2, 2, 2, 5, 2, 2, 9, 9, 9, 9, 9, 9, 9, 9, 9},
	{2, 2, 2, 5, 2, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9},
	{2, 2, 2, 5, 2, 9, 9, 9, 9, 9, 9, 9, 10, 9, 9},
	{2, 2, 2, 5, 2, 2, 9, 9, 9, 9, 9, 9, 9, 9, 9},
	{2, 2, 2, 5, 2, 2, 9, 9, 9, 9, 9, 9, 9, 9, 9},
	{2, 2, 2, 5, 2, 9, 9, 9, 9, 9, 10, 9, 9, 9, 9},
	{2, 2, 2, 5, 2, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9},
	{2, 2, 2, 5, 2, 2, 9, 9, 9, 9, 9, 9, 9, 9, 9},
	{2, 2, 2, 5, 2, 2, 9, 9, 9, 9, 9, 9, 9, 9, 9},
	{2, 2, 2, 5, 2, 9, 9, 9, 9, 9, 9, 9, 10, 9, 9},
	{2, 2, 2, 5, 2, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9},
	{2, 2, 2, 5, 2, 2, 9, 9, 9, 9, 9, 9, 9, 9, 9},
	{2, 2, 2, 5, 2, 2, 9, 9, 9, 9, 9, 9, 9, 9, 9},
	{2, 2, 2, 5, 2, 2, 9, 9, 9, 10, 9, 9, 9, 9, 9},
	{2, 2, 2, 5, 2, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9},
	{2, 2, 2, 5, 2, 9, 9, 9, 9, 9, 9, 9, 9, 9, 9},
	{2, 2, 2, 5, 2, 2, 9, 9, 9, 9, 9, 9, 9, 9, 9},
	{2, 2, 2, 5, 2, 2, 9, 9, 9, 9, 10, 9, 9, 9, 9},
	{2, 2, 2, 5, 2, 2, 9, 9, 9, 9, 9, 9, 9, 9, 9},
	{2, 2, 2, 5, 2, 2, 9, 9, 9, 9, 9, 9, 9, 9, 9},
	{2, 2, 2, 5, 2, 2, 2, 9, 9, 9, 9, 9, 9, 9, 9},
	{2, 2, 2, 5, 2, 2, 2, 9, 9, 9, 9, 9, 9, 9, 9},
	{2, 2, 2, 5, 2, 2, 2, 9, 9, 9, 9, 9, 9, 9, 9},
	{2, 2, 2, 5, 2, 2, 2, 2, 9, 9, 9, 9, 9, 9, 9},
	{0, 2, 2, 5, 2, 2, 2, 2, 0, 0, 9, 9, 9, 9, 9},
	{0, 0, 2, 5, 2, 2, 2, 0, 0, 0, 0, 0, 9, 9, 9},
	{0, 0, 0, 1, 1, 1, 1, 0, 0, 0, 8, 0, 0, 0, 0},
	{7, 0, 0, 1, 1, 0, 1, 1, 0, 0, 0, 0, 0, 0, 7},
	{7, 0, 8, 0, 1, 0, 0, 1, 1, 0, 0, 0, 0, 0, 7},
	{0, 0, 0, 0, 1, 1, 0, 0, 1, 1, 0, 8, 0, 0, 0},
	{0, 1, 1, 0, 0, 1, 1, 0, 0, 1, 1, 0, 0, 0, 0},
	{1, 1, 0, 0, 0, 0, 1, 0, 0, 0, 1, 1, 0, 0, 0},
	{1, 0, 0, 6, 6, 0, 1, 0, 0, 0, 0, 1, 1, 0, 0},
}

func isBearSolid(px, py float64) bool {
	points := [][2]float64{{px + 2, py + 5}, {px + 15, py + 5}, {px + 2, py + 15}, {px + 15, py + 15}, {px + 8, py + 10}}
	for _, p := range points {
		tx := int(p[0]) / tileSize
		ty := int(p[1]) / tileSize
		if tx < 0 || ty < 0 || tx >= mapCols || ty >= mapRows {
			continue
		}
		t := lookoutMap[ty][tx]
		// same solids as player, plus ladder
		if t == 2 || t == 4 || t == 6 || t == 7 || t == 9 || t == 10 || t == 5 {
			return true
		}
	}
	return false
}

type botState struct {
	Active    bool
	State     playerState
	TargetX   float64
	TargetY   float64
	WaitUntil time.Time
	NextThink time.Time
}

var (
	upgrader = websocket.Upgrader{
		CheckOrigin: func(r *http.Request) bool { return true },
	}
	mu            sync.Mutex
	clients       = make(map[*websocket.Conn]*client)
	colors        = []string{"#2f6f8f", "#d08a4a", "#7a5fa8", "#3f8f6a", "#c85a6a"}
	nextCol       = 0
	bear          = bearState{}
	bearSpawnAt   time.Time
	bearScheduled bool
	bearEatID     string
	bearEatSec    float64
	roamBot       botState
	emptySince    time.Time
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

func randInt(n int) int {
	if n <= 0 {
		return 0
	}
	return mathrand.Intn(n)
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
	existing := make([]playerState, 0, len(clients)+1)
	for _, other := range clients {
		if other.conn == conn || !other.announced {
			continue
		}
		existing = append(existing, other.state)
	}
	if roamBot.Active {
		existing = append(existing, roamBot.State)
	}
	_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	_ = conn.WriteMessage(websocket.TextMessage, mustJSON(map[string]interface{}{
		"type":    "welcome",
		"id":      id,
		"color":   color,
		"players": existing,
		"bear":    bear,
	}))
	// schedule bear when first player arrives
	if !bear.Active && !bearScheduled {
		bearScheduled = true
		bearSpawnAt = time.Now().Add(10 * time.Second)
	}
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
			if in.Color != "" {
				cur.state.Color = in.Color
				cur.color = in.Color
			}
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

func bearLoop() {
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	last := time.Now()
	for now := range ticker.C {
		dt := now.Sub(last).Seconds() * 1000 // ms
		if dt > 100 {
			dt = 100
		}
		last = now

		mu.Lock()
		// count announced players
		announced := 0
		for _, c := range clients {
			if !c.announced {
				continue
			}
			announced++
		}
		if announced == 0 {
			// keep schedule/bear so quick reconnects don't make it disappear
			if roamBot.Active {
				roamBot = botState{}
			}
			if emptySince.IsZero() {
				emptySince = now
			}
			// if empty for long enough, reset spawn schedule so next real join gets full 10s
			if now.Sub(emptySince) > 30*time.Second {
				bear = bearState{}
				bearScheduled = false
				bearSpawnAt = time.Time{}
				bearEatID = ""
				bearEatSec = 0
			}
			mu.Unlock()
			continue
		}
		// if lobby was empty and a player returned, give a fresh 10s spawn window
		if !emptySince.IsZero() {
			emptySince = time.Time{}
			if !bear.Active {
				bearScheduled = true
				bearSpawnAt = now.Add(10 * time.Second)
				bearEatID = ""
				bearEatSec = 0
			}
		}

		// solo bot: make the world feel alive when there's only one real player
		if announced == 1 && !roamBot.Active {
			spawnSpots := [][2]float64{{2 * 16, 35 * 16}, {5 * 16, 34 * 16}, {8 * 16, 35 * 16}, {11 * 16, 35 * 16}, {13 * 16, 35 * 16}}
			spawn := spawnSpots[randInt(len(spawnSpots))]
			roamBot = botState{
				Active: true,
				State: playerState{
					ID:    "bot-roamer",
					Color: colors[randInt(len(colors))],
					X:     spawn[0],
					Y:     spawn[1],
					Dir:   1,
					Step:  0,
					Phase: "play",
				},
				TargetX:   spawn[0],
				TargetY:   spawn[1],
				WaitUntil: now.Add(300 * time.Millisecond),
				NextThink: now,
			}
			broadcastLocked(mustJSON(map[string]interface{}{"type": "join", "player": roamBot.State}), nil)
		} else if announced > 1 && roamBot.Active {
			leaveID := roamBot.State.ID
			roamBot = botState{}
			broadcastLocked(mustJSON(map[string]interface{}{"type": "leave", "id": leaveID}), nil)
		}

		// move bot
		if roamBot.Active && roamBot.State.Phase != "dead" {
			if now.After(roamBot.WaitUntil) {
				dx := roamBot.TargetX - roamBot.State.X
				dy := roamBot.TargetY - roamBot.State.Y
				dist := math.Sqrt(dx*dx + dy*dy)
				if dist < 2 {
					roamBot.State.Step = 0
					// pick next roam target (ground-level wandering)
					choices := [][2]float64{
						{1 * 16, 35 * 16}, {2 * 16, 35 * 16}, {4 * 16, 35 * 16}, {6 * 16, 35 * 16},
						{8 * 16, 35 * 16}, {10 * 16, 35 * 16}, {12 * 16, 35 * 16}, {13 * 16, 35 * 16},
						{3 * 16, 34 * 16}, {7 * 16, 35 * 16}, {9 * 16, 34 * 16},
					}
					pick := choices[randInt(len(choices))]
					roamBot.TargetX = pick[0]
					roamBot.TargetY = pick[1]
					roamBot.WaitUntil = now.Add(time.Duration(200+randInt(900)) * time.Millisecond)
				} else {
					step := 0.055 * dt
					if step > dist {
						step = dist
					}
					roamBot.State.X += (dx / dist) * step
					roamBot.State.Y += (dy / dist) * step
					if dx > 0.5 {
						roamBot.State.Dir = 1
					} else if dx < -0.5 {
						roamBot.State.Dir = -1
					}
					roamBot.State.Step = int(now.UnixMilli()/140) % 4
				}
			} else {
				roamBot.State.Step = 0
			}
			broadcastLocked(mustJSON(map[string]interface{}{"type": "state", "player": roamBot.State}), nil)
		}

		// schedule/spawn
		if !bear.Active && !bearScheduled {
			bearScheduled = true
			bearSpawnAt = now.Add(10 * time.Second)
		}
		if !bear.Active && bearScheduled && now.After(bearSpawnAt) {
			side := randInt(4)
			var x, y float64
			switch side {
			case 0:
				x, y = -28, float64(randInt(mapRows*tileSize))
			case 1:
				x, y = float64(mapCols*tileSize+12), float64(randInt(mapRows*tileSize))
			case 2:
				x, y = float64(randInt(mapCols*tileSize)), -28
			default:
				x, y = float64(randInt(mapCols*tileSize)), float64(mapRows*tileSize+12)
			}
			dir := 1
			if x >= float64(mapCols*tileSize/2) {
				dir = -1
			}
			bear = bearState{Active: true, X: x, Y: y, Dir: dir, Moving: false}
			bearScheduled = false
		}

		if bear.Active {
			// find nearest announced living target (real players + solo bot)
			var target *client
			minDist := math.MaxFloat64
			for _, c := range clients {
				if !c.announced || c.state.Phase == "dead" {
					continue
				}
				dx := c.state.X - bear.X
				dy := c.state.Y - bear.Y
				d := math.Sqrt(dx*dx + dy*dy)
				if d < minDist {
					minDist = d
					target = c
				}
			}
			// include bot as target candidate
			botTarget := false
			if roamBot.Active && roamBot.State.Phase != "dead" {
				dx := roamBot.State.X - bear.X
				dy := roamBot.State.Y - bear.Y
				d := math.Sqrt(dx*dx + dy*dy)
				if d < minDist {
					minDist = d
					target = nil
					botTarget = true
				}
			}

			var targetX, targetY float64
			var targetID string
			hasTarget := false
			if botTarget {
				targetX, targetY, targetID = roamBot.State.X, roamBot.State.Y, roamBot.State.ID
				hasTarget = true
			} else if target != nil {
				targetX, targetY, targetID = target.state.X, target.state.Y, target.state.ID
				hasTarget = true
			}

			if hasTarget {
				dx := targetX - bear.X
				dy := targetY - bear.Y
				dist := math.Sqrt(dx*dx + dy*dy)
				if dx > 1 {
					bear.Dir = 1
				} else if dx < -1 {
					bear.Dir = -1
				}
				moved := false
				speed := 0.045
				if dist > 0.5 {
					step := speed * dt
					if step > dist {
						step = dist
					}
					mx := (dx / dist) * step
					my := (dy / dist) * step
					tryX := bear.X + mx
					if !isBearSolid(tryX, bear.Y) {
						bear.X = tryX
						moved = true
					}
					tryY := bear.Y + my
					if !isBearSolid(bear.X, tryY) {
						bear.Y = tryY
						moved = true
					}
				}
				bear.Moving = moved

				// server-side eat timer so idle/disconnected-feeling players don't stall the bear
				touching := math.Abs(targetX-bear.X) < 12 && math.Abs(targetY-bear.Y) < 12
				if touching {
					if bearEatID != targetID {
						bearEatID = targetID
						bearEatSec = 0
					}
					bearEatSec += dt / 1000.0
					if bearEatSec >= 2.0 {
						if botTarget {
							roamBot.State.Phase = "dead"
							broadcastLocked(mustJSON(map[string]interface{}{"type": "state", "player": roamBot.State}), nil)
						} else if target != nil {
							target.state.Phase = "dead"
							broadcastLocked(mustJSON(map[string]interface{}{"type": "state", "player": target.state}), nil)
						}
						bearEatID = ""
						bearEatSec = 0
					}
				} else if bearEatID == targetID {
					bearEatSec -= dt / 900.0
					if bearEatSec < 0 {
						bearEatSec = 0
						bearEatID = ""
					}
				}
			} else {
				bearEatID = ""
				bearEatSec = 0
			}

			msg := mustJSON(map[string]interface{}{
				"type": "bear",
				"bear": bear,
			})
			broadcastLocked(msg, nil)
		} else {
			bearEatID = ""
			bearEatSec = 0
		}
		mu.Unlock()
	}
}

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8183"
	}
	go bearLoop()
	log.Printf("lookout server listening on :%s", port)
	log.Fatal(http.ListenAndServe(":"+port, http.HandlerFunc(wsHandler)))
}
