package main

import (
	"strings"
	"time"
)

func royaleProfile() snakeProfile {
	return snakeProfile{version: "royale-3", color: "#405CAA", choose: func(s *solver, own *snakeState, opponents []*snakeState, food cells, input *moveInput) (int, int) {
		if !strings.Contains(input.Game.Ruleset.Name+" "+input.Game.Map, "royale") {
			return s.choose(own, opponents, food)
		}
		shrink := input.Game.Ruleset.Settings.Royale.ShrinkEveryNTurns
		untilShrink := 0
		if shrink > 0 {
			untilShrink = shrink - input.Turn%shrink
		}
		s.rootMoveCosts = s.royaleEdgeCosts(own.head(), untilShrink)
		budget := maxSearchBudget
		if s.straightHitsWall(own) {
			budget = 8 * time.Millisecond
		} else if input.Turn < 8 {
			budget = 35 * time.Millisecond
		}
		if deadline := time.Now().Add(budget); deadline.Before(s.deadline) {
			s.deadline = deadline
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
