package main

func constrictProfile() snakeProfile {
	return snakeProfile{version: "constrict-1", color: "#983D55", choose: func(s *solver, own *snakeState, opponents []*snakeState, food cells, _ *moveInput) (int, int) {
		if !s.constrictor {
			return s.choose(own, opponents, food)
		}
		return s.chooseArena(own, opponents, cells{}, s.evaluateConstrict, 5)
	}}
}
