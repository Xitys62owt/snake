package main

import "strings"

func royaleProfile() snakeProfile {
	return snakeProfile{version: "royale-2", color: "#405CAA", choose: func(s *solver, own *snakeState, opponents []*snakeState, food cells, input *moveInput) (int, int) {
		if !strings.Contains(input.Game.Ruleset.Name+" "+input.Game.Map, "royale") {
			return s.choose(own, opponents, food)
		}
		shrink := input.Game.Ruleset.Settings.Royale.ShrinkEveryNTurns
		untilShrink := 0
		if shrink > 0 {
			untilShrink = shrink - input.Turn%shrink
		}
		evaluate := func(own *snakeState, opponents []*snakeState, food cells) float64 {
			return s.evaluateRoyale(own, opponents, food, untilShrink)
		}
		if len(opponents) == 1 {
			s.duelEvaluation = evaluate
			return s.choose(own, opponents, food)
		}
		return s.chooseArena(own, opponents, food, evaluate, 3)
	}}
}
