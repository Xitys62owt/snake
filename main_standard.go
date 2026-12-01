package main

func standardProfile() snakeProfile {
	return snakeProfile{version: "standard-2", color: "#286D56", choose: func(s *solver, own *snakeState, opponents []*snakeState, food cells, input *moveInput) (int, int) {
		if len(opponents) < 2 || s.constrictor {
			return s.choose(own, opponents, food)
		}
		evaluate := s.evaluateStandard
		if input.Turn < 15 && s.standardHasRoomToOpen(own, opponents, food) {
			initialLength := len(own.body)
			evaluate = func(next *snakeState, rivals []*snakeState, remainingFood cells) float64 {
				return s.standardScore(next, rivals, remainingFood, initialLength)
			}
		}
		return s.chooseArena(own, opponents, food, evaluate, 3)
	}}
}
