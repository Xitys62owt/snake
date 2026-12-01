package main

import "time"

func constrictProfile() snakeProfile {
	return snakeProfile{version: "constrict-2", color: "#983D55", choose: func(s *solver, own *snakeState, opponents []*snakeState, food cells, _ *moveInput) (int, int) {
		if !s.constrictor {
			return s.choose(own, opponents, food)
		}
		deadline := time.Now().Add(25 * time.Millisecond)
		if deadline.Before(s.deadline) {
			s.deadline = deadline
		}
		return s.chooseConstrict(own, opponents)
	}}
}
