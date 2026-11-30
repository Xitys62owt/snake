package main

func standardProfile() snakeProfile {
	return snakeProfile{version: "standard-1", color: "#286D56", choose: func(s *solver, own *snakeState, opponents []*snakeState, food cells, _ *moveInput) (int, int) {
		if len(opponents) < 2 || s.constrictor {
			return s.choose(own, opponents, food)
		}
		return s.chooseArena(own, opponents, food, s.evaluateStandard, 3)
	}}
}
