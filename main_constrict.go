package main

import "time"

func constrictProfile() snakeProfile {
	return snakeProfile{version: "constrict-4", color: "#983D55", choose: func(s *solver, own *snakeState, opponents []*snakeState, food cells, input *moveInput) (int, int) {
		if !s.constrictor {
			return s.choose(own, opponents, food)
		}
		if s.expired() || s.constrictStraightBlocked(own, opponents) || input.Game.Timeout > 0 && input.previousLatency() >= float64(input.Game.Timeout) {
			return s.constrictQuickMove(own, opponents), 0
		}
		deadline := time.Now().Add(25 * time.Millisecond)
		if deadline.Before(s.deadline) {
			s.deadline = deadline
		}
		return s.chooseConstrict(own, opponents)
	}}
}
