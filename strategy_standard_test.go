package main

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"
)

func TestStandardAvoidsThirdSnakeHeadCollision(t *testing.T) {
	g := boardGrid(7, 7, false)
	s := newSolver(g, cells{}, 0, false, 0, context.Background(), time.Now().Add(time.Second))
	own := s.intern([]int{23, 22, 21}, 80)
	rivals := []*snakeState{s.intern([]int{25, 26, 27, 20}, 80), s.intern([]int{30, 37, 38, 39}, 80)}
	var food cells
	food.add(24)
	food.add(16)
	direction, depth := s.chooseArena(own, rivals, food, s.evaluateStandard, 2)
	if directions[direction] != "down" || depth != 2 {
		t.Fatalf("got %s at depth %d, want the uncontested food down", directions[direction], depth)
	}
}

func TestArenaProfilesAdvertiseVersion(t *testing.T) {
	for mode, version := range map[string]string{"duel": "go-4", "standard": "standard-1", "royale": "royale-1", "constrict": "constrict-2"} {
		profile, ok := profileFor(mode)
		if !ok {
			t.Fatalf("missing %s profile", mode)
		}
		server := newServer(0)
		server.profile = profile
		response := httptest.NewRecorder()
		server.handler().ServeHTTP(response, httptest.NewRequest("GET", "/", nil))
		var result map[string]string
		if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil || result["version"] != version {
			t.Fatalf("%s got %s, want %s", mode, response.Body, version)
		}
	}
	if _, ok := profileFor("typo"); ok {
		t.Fatal("unknown profiles must be rejected")
	}
}
