package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"math"
	"net"
	"net/http"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

type point struct {
	X int
	Y int
}

type snakeInput struct {
	ID      string
	Body    []point
	Health  int
	Latency json.RawMessage
}

type moveInput struct {
	Game struct {
		ID      string
		Map     string
		Timeout int
		Ruleset struct {
			Name     string
			Settings struct {
				HazardDamagePerTurn int
				Royale              struct{ ShrinkEveryNTurns int }
			}
		}
	}
	Turn  int
	Board struct {
		Width, Height int
		Food, Hazards []point
		Snakes        []snakeInput
	}
	You snakeInput
}

type placedSnake struct {
	body   []int
	health int
}

type position struct {
	grid          *grid
	own           placedSnake
	opponents     []placedSnake
	food, hazards cells
	constrictor   bool
}

func (p *moveInput) setup() (position, bool) {
	b := &p.Board
	if b.Width < 1 || b.Width > maxBoardSide || b.Height < 1 || b.Height > maxBoardSide || len(b.Snakes) > 16 {
		return position{}, false
	}
	modes := p.Game.Ruleset.Name + " " + p.Game.Map
	g := boardGrid(b.Width, b.Height, strings.Contains(modes, "wrapped"))
	index := func(c point) (int, bool) {
		return c.Y*g.width + c.X, c.X >= 0 && c.X < g.width && c.Y >= 0 && c.Y < g.height
	}
	parseBody := func(s snakeInput) []int {
		if len(s.Body) == 0 || len(s.Body) > g.size+2 || s.Health < 0 || s.Health > 100 {
			return nil
		}
		result := make([]int, len(s.Body))
		for i, p := range s.Body {
			cell, ok := index(p)
			if !ok {
				return nil
			}
			result[i] = cell
		}
		return result
	}
	own := parseBody(p.You)
	if own == nil {
		return position{}, false
	}
	result := position{grid: g, own: placedSnake{own, p.You.Health}, constrictor: strings.Contains(modes, "constrictor")}
	for _, rival := range b.Snakes {
		if rival.ID == p.You.ID {
			continue
		}
		body := parseBody(rival)
		if body == nil {
			return position{}, false
		}
		result.opponents = append(result.opponents, placedSnake{body, rival.Health})
	}
	for _, tile := range b.Food {
		cell, ok := index(tile)
		if !ok {
			return position{}, false
		}
		result.food.add(cell)
	}
	for _, tile := range b.Hazards {
		cell, ok := index(tile)
		if !ok {
			return position{}, false
		}
		result.hazards.add(cell)
	}
	return result, true
}

type turnTiming struct {
	turn     int
	response time.Duration
	network  time.Duration
	seen     time.Time
}

const maxSearchBudget = 125 * time.Millisecond
const responseReserve = 175 * time.Millisecond

type snakeServer struct {
	tailWeight float64
	searchSlot chan struct{}
	mu         sync.Mutex
	timing     map[string]turnTiming
	profile    snakeProfile
}

type snakeProfile struct {
	version, color string
	choose         func(*solver, *snakeState, []*snakeState, cells, *moveInput) (int, int)
}

func profileFor(mode string) (snakeProfile, bool) {
	switch mode {
	case "duel":
		return snakeProfile{version: "go-4", color: "#426B49"}, true
	case "standard":
		return standardProfile(), true
	case "royale":
		return royaleProfile(), true
	case "constrict":
		return constrictProfile(), true
	default:
		return snakeProfile{}, false
	}
}

func newServer(tailWeight float64) *snakeServer {
	profile, _ := profileFor("duel")
	return &snakeServer{tailWeight: tailWeight, searchSlot: make(chan struct{}, 1), timing: make(map[string]turnTiming), profile: profile}
}

func (s *snakeServer) budget(p *moveInput, started time.Time) (time.Duration, time.Duration) {
	timeout := time.Duration(p.Game.Timeout) * time.Millisecond
	if p.Game.Timeout <= 0 || p.Game.Timeout > 10000 {
		timeout = 500 * time.Millisecond
	}
	s.mu.Lock()
	previous, ok := s.timing[p.Game.ID]
	s.mu.Unlock()
	network := 100 * time.Millisecond
	if ok && previous.turn < p.Turn && started.Sub(previous.seen) < 10*time.Minute {
		network = max(network, previous.network)
		if previous.turn == p.Turn-1 {
			if observed := p.previousLatency(); observed > 0 {
				sample := max(0, time.Duration(observed*float64(time.Millisecond))-previous.response)
				network = max(100*time.Millisecond, sample, (network*7+sample)/8)
			}
		}
	}
	return max(0, min(maxSearchBudget, timeout*2/5, timeout-responseReserve-network)), network
}

func (p *moveInput) previousLatency() float64 {
	latency, err := strconv.ParseFloat(strings.Trim(string(p.You.Latency), "\""), 64)
	if err == nil && latency > 0 && latency <= 10000 {
		return latency
	}
	return 0
}

func (s *snakeServer) remember(id string, timing turnTiming) {
	if id == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if previous, found := s.timing[id]; found && previous.turn >= timing.turn {
		return
	}
	if len(s.timing) >= 1024 {
		for gameID, old := range s.timing {
			if timing.seen.Sub(old.seen) > 10*time.Minute {
				delete(s.timing, gameID)
			}
		}
		if _, found := s.timing[id]; !found && len(s.timing) >= 1024 {
			return
		}
	}
	s.timing[id] = timing
}

func writeJSON(w http.ResponseWriter, payload any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(payload)
}

func (s *snakeServer) move(w http.ResponseWriter, r *http.Request) {
	started := time.Now()
	var input moveInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&input); err != nil {
		http.Error(w, "Invalid Battlesnake request", http.StatusBadRequest)
		return
	}
	board, ok := input.setup()
	if !ok {
		http.Error(w, "Invalid Battlesnake board", http.StatusBadRequest)
		return
	}
	budget, network := s.budget(&input, started)
	engine := newSolver(board.grid, board.hazards, input.Game.Ruleset.Settings.HazardDamagePerTurn,
		board.constrictor, s.tailWeight, r.Context(), started.Add(budget))
	own := engine.intern(board.own.body, board.own.health)
	opponents := make([]*snakeState, len(board.opponents))
	for i, rival := range board.opponents {
		opponents[i] = engine.intern(rival.body, rival.health)
	}
	var direction, depth int
	select {
	case s.searchSlot <- struct{}{}:
		defer func() { <-s.searchSlot }()
		if s.profile.choose != nil {
			direction, depth = s.profile.choose(engine, own, opponents, board.food, &input)
		} else {
			direction, depth = engine.choose(own, opponents, board.food)
		}
	default:
		if board.constrictor {
			direction = engine.constrictQuickMove(own, opponents)
		} else {
			direction = engine.fallback(own, opponents, board.food)
		}
	}
	if board.constrictor {
		if safe := engine.constrictValidateMove(own, opponents, direction); safe != direction {
			direction, depth = safe, 0
		}
	}
	w.Header().Set("X-Battlesnake-Depth", strconv.Itoa(depth))
	writeJSON(w, map[string]string{"move": directions[direction]})
	s.remember(input.Game.ID, turnTiming{input.Turn, time.Since(started), network, started})
}

func (s *snakeServer) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]string{"apiversion": "1", "color": s.profile.color, "version": s.profile.version})
	})
	mux.HandleFunc("POST /start", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, map[string]string{}) })
	mux.HandleFunc("POST /move", s.move)
	mux.HandleFunc("POST /end", func(w http.ResponseWriter, r *http.Request) {
		var input moveInput
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&input) == nil && input.Game.ID != "" {
			s.mu.Lock()
			delete(s.timing, input.Game.ID)
			s.mu.Unlock()
		}
		writeJSON(w, map[string]string{})
	})
	return mux
}

func environment(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func main() {
	host := flag.String("host", "0.0.0.0", "HTTP interface")
	port := flag.String("port", environment("PORT", "8080"), "HTTP port")
	mode := flag.String("mode", environment("SNAKE_MODE", "duel"), "duel, standard, royale or constrict")
	weight, err := strconv.ParseFloat(environment("SNAKE_TAIL_WEIGHT", "0"), 64)
	if err != nil {
		log.Fatal("SNAKE_TAIL_WEIGHT must be a number")
	}
	tailWeight := flag.Float64("tail-weight", weight, "opponent tail pursuit weight (0–10)")
	flag.Parse()
	profile, ok := profileFor(*mode)
	if !ok {
		log.Fatal("SNAKE_MODE must be duel, standard, royale or constrict")
	}
	if math.IsNaN(*tailWeight) || *tailWeight < 0 || *tailWeight > 10 {
		log.Fatal("tail weight must be between 0 and 10")
	}
	runtime.GOMAXPROCS(1)
	listener, err := net.Listen("tcp", net.JoinHostPort(*host, *port))
	if err != nil {
		log.Fatal(err)
	}
	bot := newServer(*tailWeight)
	bot.profile = profile
	server := &http.Server{Handler: bot.handler(), ReadHeaderTimeout: 2 * time.Second,
		ReadTimeout: 3 * time.Second, WriteTimeout: 3 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16 << 10,
	}
	fmt.Printf("Battlesnake listening on %s\n", listener.Addr())
	log.Fatal(server.Serve(listener))
}
