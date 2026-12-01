package main

import "time"

func constrictProfile() snakeProfile {
	return snakeProfile{version: "constrict-3", color: "#983D55", choose: func(s *solver, own *snakeState, opponents []*snakeState, food cells, _ *moveInput) (int, int) {
		if !s.constrictor {
			return s.choose(own, opponents, food)
		}
		budget := 25 * time.Millisecond
		if s.constrictStraightHitsWall(own) {
			budget = 4 * time.Millisecond
		}
		deadline := time.Now().Add(budget)
		if deadline.Before(s.deadline) {
			s.deadline = deadline
		}
		return s.chooseConstrict(own, opponents)
	}}
}
