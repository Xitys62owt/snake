package main

import (
	"context"
	"testing"
	"time"
)

func TestRoyaleFoodReachCountsHazardDamage(t *testing.T) {
	g := boardGrid(5, 5, false)
	var hazards, free, food cells
	hazards.add(12)
	for _, cell := range []int{6, 7, 8, 12, 13} {
		free.add(cell)
	}
	food.add(13)
	s := newSolver(g, hazards, 14, false, 0, context.Background(), time.Now().Add(time.Second))
	own := s.intern([]int{11, 10, 15}, 4)
	if _, cost := s.royaleReach(own, free, food); cost != 4 {
		t.Fatalf("got food cost %d, want 4 via the safe path", cost)
	}
	food.add(12)
	if _, cost := s.royaleReach(own, free, food); cost != 1 {
		t.Fatalf("got food cost %d, want 1 to food on a hazard", cost)
	}
}

func TestRoyaleSearchEscapesLethalHazard(t *testing.T) {
	g := boardGrid(5, 5, false)
	var hazards, food cells
	hazards.add(12)
	food.add(16)
	s := newSolver(g, hazards, 14, false, 0, context.Background(), time.Now().Add(time.Second))
	own := s.intern([]int{11, 10, 5}, 1)
	rivals := []*snakeState{s.intern([]int{23, 24, 19}, 85)}
	evaluate := func(own *snakeState, opponents []*snakeState, food cells) float64 {
		return s.evaluateRoyale(own, opponents, food, 2)
	}
	direction, depth := s.chooseArena(own, rivals, food, evaluate, 2)
	if directions[direction] != "up" || depth != 2 {
		t.Fatalf("got %s at depth %d, want food up", directions[direction], depth)
	}
}

func TestRoyaleMarginTracksAsymmetricSafeZone(t *testing.T) {
	g := boardGrid(7, 7, false)
	var hazards cells
	for y := range 7 {
		for x := range 3 {
			hazards.add(y*7 + x)
		}
	}
	s := newSolver(g, hazards, 14, false, 0, context.Background(), time.Now().Add(time.Second))
	if edge, middle := s.royaleMargin(24), s.royaleMargin(25); edge != 0 || middle != 1 {
		t.Fatalf("got margins at the zone edge and middle %d and %d, want 0 and 1", edge, middle)
	}
}
