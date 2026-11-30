package main

import (
	"context"
	"testing"
	"time"
)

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
