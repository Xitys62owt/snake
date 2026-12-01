package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestConstrictTurnsAtWall(t *testing.T) {
	g := boardGrid(5, 5, false)
	s := newSolver(g, cells{}, 0, true, 0, context.Background(), time.Now().Add(time.Second))
	own := s.intern([]int{24, 19, 19}, 100)
	if !s.straightHitsWall(own) {
		t.Fatal("repeating up from the top edge would hit the wall")
	}
	if !s.straightHitsWall(s.intern([]int{24, 23, 23}, 100)) {
		t.Fatal("repeating right from the top-right corner would hit the wall")
	}
	if s.straightHitsWall(s.intern([]int{23, 22, 22}, 100)) {
		t.Fatal("moving parallel to the top edge still has room")
	}
	profile := constrictProfile()
	direction, depth := profile.choose(s, own, nil, cells{}, &moveInput{})
	if directions[direction] != "left" || depth != 0 {
		t.Fatalf("got %s at depth %d, want a quick left turn", directions[direction], depth)
	}
}

func TestConstrictTurnsBeforeOpponentTail(t *testing.T) {
	g := boardGrid(7, 7, false)
	s := newSolver(g, cells{}, 0, true, 0, context.Background(), time.Now().Add(time.Second))
	own := s.intern([]int{24, 17, 10, 10}, 100)
	rival := s.intern([]int{32, 39, 38, 31}, 100)
	opponents := []*snakeState{rival}
	if !s.constrictStraightBlocked(own, opponents) {
		t.Fatal("the opponent's tail occupies the cell straight ahead")
	}
	direction, depth := constrictProfile().choose(s, own, opponents, cells{}, &moveInput{})
	if directions[direction] != "left" || depth != 0 {
		t.Fatalf("got %s at depth %d, want a quick left turn", directions[direction], depth)
	}
	if checked := s.constrictValidateMove(own, opponents, 0); checked != direction {
		t.Fatalf("guard returned %s for a move into an occupied tail", directions[checked])
	}
}

func TestConstrictUsesQuickMoveAfterTimeout(t *testing.T) {
	g := boardGrid(7, 7, false)
	s := newSolver(g, cells{}, 0, true, 0, context.Background(), time.Now().Add(time.Second))
	own := s.intern([]int{24, 17, 10, 10}, 100)
	input := &moveInput{}
	input.Game.Timeout = 500
	input.You.Latency = json.RawMessage(`"500"`)
	_, depth := constrictProfile().choose(s, own, nil, cells{}, input)
	if depth != 0 {
		t.Fatalf("got depth %d, want a quick move after the reported timeout", depth)
	}
}

func TestConstrictTrappedCornerResponseStaysOnBoard(t *testing.T) {
	const payload = `{
		"game":{"ruleset":{"name":"constrictor"},"timeout":500},
		"board":{"width":5,"height":5,"snakes":[
			{"id":"rival","health":100,"body":[{"x":3,"y":4},{"x":3,"y":3},{"x":3,"y":3}]}
		]},
		"you":{"id":"own","health":100,"body":[{"x":4,"y":4},{"x":4,"y":3},{"x":4,"y":3}]}
	}`
	for _, scenario := range []struct {
		name string
		busy bool
	}{{"search", false}, {"busy fallback", true}} {
		t.Run(scenario.name, func(t *testing.T) {
			server := newServer(0)
			server.profile = constrictProfile()
			if scenario.busy {
				server.searchSlot <- struct{}{}
			}
			response := httptest.NewRecorder()
			server.handler().ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/move", strings.NewReader(payload)))
			var result map[string]string
			if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil || response.Code != http.StatusOK {
				t.Fatalf("got status %d and body %s", response.Code, response.Body)
			}
			if move := result["move"]; move != "left" && move != "down" {
				t.Fatalf("got %q, only left and down stay on the board", move)
			}
		})
	}
}

func TestConstrictLongestPathCannotRevisitJunction(t *testing.T) {
	g := boardGrid(5, 5, false)
	var free cells
	for _, cell := range []int{7, 11, 12, 13, 14, 18} {
		free.add(cell)
	}
	if path := g.constrictPath(2, free); path != 4 {
		t.Fatalf("got path length %d, want 4 across the junction", path)
	}
}

func TestConstrictTransitionKeepsOccupiedTail(t *testing.T) {
	g := boardGrid(5, 5, false)
	s := newSolver(g, cells{}, 0, true, 0, context.Background(), time.Now().Add(time.Second))
	before := s.intern([]int{11, 10, 10}, 100)
	options := s.options(before, cells{})
	for _, move := range options.options[:options.count] {
		if move.direction != 1 {
			continue
		}
		next, _, _ := s.resolveArena([]motion{move}, &cells{})
		if next == nil || next.health != 100 || len(next.body) != 4 || next.tail() != 10 || !next.remaining.has(10) {
			t.Fatalf("wrong constrictor growth: %+v", next)
		}
		return
	}
	t.Fatal("missing right move")
}

func TestConstrictIsolatedRouteFavorsLongerBranch(t *testing.T) {
	g := boardGrid(5, 5, false)
	s := newSolver(g, cells{}, 0, true, 0, context.Background(), time.Now().Add(time.Second))
	var room cells
	for _, cell := range []int{11, 10, 5, 0, 13, 14, 19, 24, 23} {
		room.add(cell)
	}
	direction, length := s.chooseConstrictPath(12, 3, room)
	if directions[direction] != "right" || length != 5 {
		t.Fatalf("got %s and %d steps, want right and 5 steps", directions[direction], length)
	}
}

func TestConstrictCollisionClearsBodiesAndPreservesGrowthOrder(t *testing.T) {
	board := constrictBoard{
		heads:   [4]int{4, 6, 17, -1},
		lengths: [4]int{3, 3, 3},
		stacked: [4]int{1, 1, 1},
	}
	for i, head := range board.heads[:3] {
		board.bodies[i].add(head)
	}
	next := board.advance([4]int{5, 5, 18, -1})
	if next.heads != ([4]int{-1, -1, 18, -1}) || next.bodies[0] != (cells{}) || next.bodies[1] != (cells{}) {
		t.Fatalf("equal-length collision did not remove both bodies: %v", next.heads)
	}
	if next.lengths[2] != 3 || next.stacked[2] != 0 || !next.bodies[2].has(17) || !next.bodies[2].has(18) {
		t.Fatalf("first step should extend the occupied trail while the tail is still stacked: %+v", next)
	}
	later := next.advance([4]int{-1, -1, 19, -1})
	if later.lengths[2] != 4 || !later.bodies[2].has(17) {
		t.Fatalf("next step should grow the body and keep the original tail: %+v", later)
	}
}
