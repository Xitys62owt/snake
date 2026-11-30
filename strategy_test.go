package main

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestDuelGrowthPrefersFoodWeCanReachFirst(t *testing.T) {
	g := boardGrid(11, 11, false)
	growthEffect := func(foodCell int) float64 {
		s := newSolver(g, cells{}, 0, false, 0, context.Background(), time.Now().Add(time.Second))
		own := s.intern([]int{24, 13, 2}, 85)
		rival := s.intern([]int{96, 107, 118, 119, 120, 109}, 85)
		var food cells
		food.add(foodCell)
		base := s.evaluate(own, rival, food)
		clear(s.evaluated)
		s.prioritizeGrowth = true
		return s.evaluate(own, rival, food) - base
	}
	if nearby, distant := growthEffect(25), growthEffect(97); nearby <= distant {
		t.Fatalf("growth effect near us %v, near the rival %v", nearby, distant)
	}
}

func TestDuelKeepsOptionsNearWall(t *testing.T) {
	cases := []struct {
		name                string
		own, rival, food    []int
		health, rivalHealth int
		depth, want, avoid  int
	}{
		{
			name: "avoid taking food on the wall",
			own:  []int{56, 67, 78, 89, 90, 91, 102, 103, 104, 93, 92, 81, 80, 79, 68, 57},
			rival: []int{26, 27, 28, 39, 38, 49, 50, 61, 72, 83, 84, 73, 62, 51, 40,
				41, 30, 31, 20, 19, 18, 17, 6, 7, 8, 9, 10, 21, 32, 43},
			food:   []int{44, 11, 77, 99, 55, 33, 0, 110, 42, 16, 115, 106, 59, 108},
			health: 68, rivalHealth: 95, depth: 7, want: 2, avoid: 3,
		},
		{
			name: "turn away before reaching the wall",
			own:  []int{96, 95, 94, 93, 104, 103, 92, 81, 80, 91, 102, 101, 90, 79, 68, 57, 46, 35, 36, 37, 38, 49, 48, 47, 58},
			rival: []int{64, 53, 42, 41, 40, 39, 28, 27, 26, 25, 24, 23, 34, 45, 56, 55, 44, 33, 22,
				11, 0, 1, 2, 3, 14, 15, 4, 5, 6, 7, 18, 19, 8, 9, 10, 21},
			food:   []int{60, 50, 61, 51, 117, 118, 20},
			health: 71, rivalHealth: 86, depth: 10, want: 0, avoid: 1,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := boardGrid(11, 11, false)
			s := newSolver(g, cells{}, 0, false, 0, context.Background(), time.Now().Add(3*time.Second))
			own, rival := s.intern(tc.own, tc.health), s.intern(tc.rival, tc.rivalHealth)
			var food cells
			for _, cell := range tc.food {
				food.add(cell)
			}
			hungry := s.intern(tc.own, 44)
			if penalties := s.wallPenalties(hungry, rival, food); penalties != ([4]float64{}) {
				t.Fatalf("wall penalties should be disabled when hungry, got %v", penalties)
			}
			s.rootWallPenalty = s.wallPenalties(own, rival, food)
			if s.rootWallPenalty[tc.avoid] != wallExitPenalty || s.rootWallPenalty[tc.want] != 0 {
				t.Fatalf("unexpected wall penalties %v", s.rootWallPenalty)
			}
			_, direction, complete := s.search(own, rival, food, tc.depth, 0, -1, -infinity, infinity)
			if !complete || direction != tc.want {
				t.Fatalf("got %s (complete=%t), want %s", directions[direction], complete, directions[tc.want])
			}
		})
	}
}

func TestDuelCanUseWallAwayFromRival(t *testing.T) {
	g := boardGrid(11, 11, false)
	s := newSolver(g, cells{}, 0, false, 0, context.Background(), time.Now().Add(time.Second))
	own := s.intern([]int{16, 27, 28, 39, 40, 51, 50, 49, 48, 47, 46, 35}, 89)
	rival := s.intern([]int{56, 67, 78, 79, 68, 57, 58, 69, 80, 81, 70, 71, 82, 83, 72, 73, 74}, 89)
	var food cells
	for _, cell := range []int{11, 99, 2, 3, 18, 9, 65, 87} {
		food.add(cell)
	}
	s.rootWallPenalty = s.wallPenalties(own, rival, food)
	if s.rootWallPenalty[1] != 0 {
		t.Fatalf("moving away from the rival should not be penalized, got %v", s.rootWallPenalty)
	}
	_, direction, complete := s.search(own, rival, food, 8, 0, -1, -infinity, infinity)
	if !complete || directions[direction] != "right" {
		t.Fatalf("got %s (complete=%t), want right", directions[direction], complete)
	}
}

func TestDuelLooksPastTemporaryPocket(t *testing.T) {
	g := boardGrid(11, 11, false)
	engine := newSolver(g, cells{}, 0, false, 0, context.Background(), time.Now().Add(2*time.Second))
	own := engine.intern([]int{72, 83, 84, 85, 74, 75, 86, 97, 108, 107, 96, 95, 106, 105, 94, 93, 104,
		103, 102, 91, 90, 89, 100, 99, 88, 77, 78, 79, 68, 69, 70, 59, 60, 61}, 87)
	rival := engine.intern([]int{12, 13, 14, 15, 16, 17, 18, 29, 28, 27, 26, 37, 36, 25, 24, 23, 22, 33,
		44, 55, 66, 67, 56, 45, 34, 35, 46, 57, 58, 47, 48, 49, 38, 39, 40, 41, 30, 19, 8, 7, 6, 5, 4, 3, 2, 1}, 47)
	var food cells
	for _, cell := range []int{63, 87, 11, 62, 115, 20} {
		food.add(cell)
	}
	if depth := engine.searchDepth(own, rival, food); depth <= maximumDepth {
		t.Fatalf("expected extended search for a pocket, got depth %d", depth)
	}
	direction, depth := engine.choose(own, []*snakeState{rival}, food)
	if directions[direction] != "right" || depth <= maximumDepth {
		t.Fatalf("got %s at depth %d, want right after depth %d", directions[direction], depth, maximumDepth)
	}
}

func TestDuelChoosesEscapeWhenEveryMoveCanLoseImmediately(t *testing.T) {
	g := boardGrid(11, 11, false)
	engine := newSolver(g, cells{}, 0, false, 0, context.Background(), time.Now().Add(time.Second))
	own := engine.intern([]int{116, 115, 114, 113, 102, 91, 90, 101, 100, 111, 110, 99, 88, 89, 78, 67, 66, 55, 56, 57, 68, 79, 80, 69, 70, 71, 82, 93, 94}, 90)
	rival := engine.intern([]int{106, 95, 96, 85, 74, 73, 84, 83, 72, 61, 60, 59, 58, 47, 46, 45, 44, 33, 34, 35, 36, 37, 26, 15, 16, 17, 18, 19, 20, 31, 30, 41, 42}, 71)
	var food cells
	for _, cell := range []int{119, 22, 1, 13} {
		food.add(cell)
	}
	score, _, _ := engine.search(own, rival, food, 1, 0, -1, -infinity, infinity)
	if score != -winScore {
		t.Fatalf("every direction should have an immediately losing reply, got %v", score)
	}
	direction, depth := engine.choose(own, []*snakeState{rival}, food)
	if directions[direction] != "down" || depth != 1 {
		t.Fatalf("got %s at depth %d, want down at depth 1", directions[direction], depth)
	}
}

func TestBitboardExpansion(t *testing.T) {
	for _, dimensions := range [][2]int{{1, 1}, {7, 7}, {11, 11}, {19, 11}, {25, 25}} {
		for _, wrapped := range []bool{false, true} {
			g := boardGrid(dimensions[0], dimensions[1], wrapped)
			for cell := range g.size {
				var single, seen cells
				single.add(cell)
				got, count := g.advance(single, &g.full, &seen)
				if expected := g.adjacent[cell]; got != expected || count != g.count(expected) {
					t.Fatalf("wrong neighbors at %v cell %d wrapped=%t", dimensions, cell, wrapped)
				}
			}
		}
	}
}

func TestSimultaneousCollisionsAndGrowth(t *testing.T) {
	g := boardGrid(11, 11, false)
	engine := newSolver(g, cells{}, 0, false, 0, context.Background(), time.Now().Add(time.Second))
	a := engine.intern([]int{59, 58, 57}, 90)
	b := engine.intern([]int{61, 62, 63}, 90)
	movement := func(state *snakeState, direction int, food cells) motion {
		moves := engine.options(state, food)
		for _, move := range moves.options[:moves.count] {
			if move.direction == direction {
				return move
			}
		}
		t.Fatalf("direction %d is missing", direction)
		return motion{}
	}
	if first, second := engine.resolve(movement(a, 1, cells{}), movement(b, 3, cells{})); first != nil || second != nil {
		t.Fatal("equal-length head collision must eliminate both snakes")
	}
	shorter := engine.intern([]int{61, 62}, 90)
	if first, second := engine.resolve(movement(a, 1, cells{}), movement(shorter, 3, cells{})); first == nil || second != nil {
		t.Fatal("the longer snake must survive a head collision")
	}
	var food cells
	food.add(60)
	if first, second := engine.resolve(movement(a, 1, food), movement(shorter, 3, food)); first == nil || second != nil || len(first.body) != 4 {
		t.Fatal("eating the same food should preserve the longer snake's advantage")
	}
	ate := movement(engine.intern(a.body, 1), 1, food).next
	if ate == nil || ate.health != 100 || len(ate.body) != 4 || ate.body[2] != ate.body[3] {
		t.Fatal("food must restore health and repeat the new tail")
	}
	tailChaser := engine.intern([]int{52, 51, 50}, 90)
	withTail := engine.intern([]int{41, 42, 53}, 90)
	withDoubleTail := engine.intern([]int{41, 42, 53, 53}, 90)
	if first, _ := engine.resolve(movement(tailChaser, 1, cells{}), movement(withTail, 3, cells{})); first == nil {
		t.Fatal("the previous tail cell must be available after it moves")
	}
	if first, _ := engine.resolve(movement(tailChaser, 1, cells{}), movement(withDoubleTail, 3, cells{})); first != nil {
		t.Fatal("a doubled tail must leave a segment in the cell")
	}
}

func TestLatencyBudgetUsesPreviousTurn(t *testing.T) {
	server := newServer(0)
	var input moveInput
	input.Game.ID, input.Game.Timeout, input.Turn = "match", 500, 8
	now := time.Now()
	if budget, _ := server.budget(&input, now); budget != 125*time.Millisecond {
		t.Fatalf("initial budget: %v", budget)
	}
	server.remember("match", turnTiming{turn: 7, response: 125 * time.Millisecond, network: 100 * time.Millisecond, seen: now.Add(-time.Second)})
	input.You.Latency = json.RawMessage(`"480"`)
	if budget, overhead := server.budget(&input, now); budget != 0 || overhead != 355*time.Millisecond {
		t.Fatalf("unexpected budget %v and overhead %v", budget, overhead)
	}
	server.remember("match", turnTiming{turn: 8, response: time.Millisecond, network: 355 * time.Millisecond, seen: now})
	input.Turn = 9
	input.You.Latency = json.RawMessage(`"101"`)
	if budget, overhead := server.budget(&input, now.Add(time.Second)); budget != 1875*time.Microsecond || overhead != 323125*time.Microsecond {
		t.Fatalf("expected gradual recovery after a spike, got budget %v and overhead %v", budget, overhead)
	}
	input.Turn = 10
	input.You.Latency = json.RawMessage(`"900"`)
	if budget, overhead := server.budget(&input, now.Add(time.Second)); budget != 0 || overhead != 355*time.Millisecond {
		t.Fatalf("used latency from a missing turn: budget %v and overhead %v", budget, overhead)
	}
}

func TestBusyServerUsesFallback(t *testing.T) {
	server := newServer(0)
	server.searchSlot <- struct{}{}
	payload := `{"game":{"id":"duel","timeout":500},"board":{"width":11,"height":11,"snakes":[{"id":"a","health":70,"body":[{"x":3,"y":4},{"x":3,"y":3}]},{"id":"b","health":70,"body":[{"x":8,"y":8},{"x":8,"y":7}]}]},"you":{"id":"a","health":70,"body":[{"x":3,"y":4},{"x":3,"y":3}]}}`
	result := httptest.NewRecorder()
	server.handler().ServeHTTP(result, httptest.NewRequest("POST", "/move", strings.NewReader(payload)))
	if result.Code != 200 || result.Header().Get("X-Battlesnake-Depth") != "0" {
		t.Fatalf("unexpected response: %d %s", result.Code, result.Body)
	}
	var answer map[string]string
	if err := json.Unmarshal(result.Body.Bytes(), &answer); err != nil || answer["move"] == "" {
		t.Fatalf("invalid response: %s", result.Body)
	}
}

func TestDuelFallbackKeepsExitAfterPassingCornerFood(t *testing.T) {
	points := func(indices ...int) []point {
		cells := make([]point, len(indices))
		for i, cell := range indices {
			cells[i] = point{X: cell % 11, Y: cell / 11}
		}
		return cells
	}
	var input moveInput
	input.Game.Ruleset.Name = "standard"
	input.Board.Width, input.Board.Height = 11, 11
	input.You = snakeInput{ID: "a", Body: points(118, 107, 96, 95, 106, 105), Health: 74}
	input.Board.Snakes = []snakeInput{
		input.You,
		{ID: "b", Body: points(86, 85, 84, 83, 82, 71, 70, 81, 80, 79, 68, 69, 58, 59, 60), Health: 99},
	}
	input.Board.Food = points(99, 33, 6, 119, 19, 1, 53, 27, 109)
	for _, tc := range []struct {
		name    string
		timeout int
		busy    bool
	}{{"budget exhausted", 100, false}, {"search busy", 500, true}} {
		t.Run(tc.name, func(t *testing.T) {
			server := newServer(0)
			if tc.busy {
				server.searchSlot <- struct{}{}
			}
			input.Game.Timeout = tc.timeout
			wire, err := json.Marshal(input)
			if err != nil {
				t.Fatal(err)
			}
			result := httptest.NewRecorder()
			server.handler().ServeHTTP(result, httptest.NewRequest("POST", "/move", strings.NewReader(string(wire))))
			var answer map[string]string
			if err := json.Unmarshal(result.Body.Bytes(), &answer); err != nil {
				t.Fatal(err)
			}
			if result.Code != 200 || result.Header().Get("X-Battlesnake-Depth") != "0" || answer["move"] != "left" {
				t.Fatalf("got status %d depth %s and move %q, want fast left", result.Code, result.Header().Get("X-Battlesnake-Depth"), answer["move"])
			}
		})
	}
}
