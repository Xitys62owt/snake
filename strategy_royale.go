package main

func (s *solver) royaleEdgeCosts(head, untilShrink int) (costs [4]float64) {
	g := s.grid
	for direction, next := range g.neighbors[head] {
		if next < 0 {
			continue
		}
		if g.neighbors[next][direction] < 0 {
			costs[direction] += 30
		}
		if s.hazards.has(next) {
			costs[direction] += 8
		} else if s.royaleMargin(next) == 0 {
			costs[direction] += 7
			if untilShrink > 0 && untilShrink <= 4 {
				costs[direction] += 9
			}
		}
	}
	return
}

func (s *solver) royaleReach(own *snakeState, free, food cells) (area, foodCost, safeCost int) {
	g := s.grid
	var pending [101]cells
	pending[0].add(own.head())
	seen := pending[0]
	foodCost, safeCost = len(pending), len(pending)
	hazardCost := 1 + min(100, max(0, s.hazardDamage))
	for cost := 0; cost <= own.health; cost++ {
		current := pending[cost]
		if !g.any(current) {
			continue
		}
		if foodCost == len(pending) && g.any(g.intersect(current, food)) {
			foodCost = cost
		}
		if cost == own.health {
			break
		}
		if safeCost == len(pending) {
			for word := range g.words {
				if current[word]&^s.hazards[word] != 0 {
					safeCost = cost
					break
				}
			}
		}
		area += g.count(current)
		next, _ := g.advance(current, &free, &seen)
		for word := range g.words {
			hazard := next[word] & s.hazards[word] &^ food[word]
			pending[cost+1][word] |= next[word] &^ hazard
			if cost+hazardCost < own.health {
				pending[cost+hazardCost][word] |= hazard
			}
		}
	}
	return
}

func (s *solver) evaluateRoyale(own *snakeState, opponents []*snakeState, food cells, untilShrink int) float64 {
	g := s.grid
	free := s.arenaFree(own, opponents, false)
	area, foodCost, safeCost := s.royaleReach(own, free, food)
	safeFree := free
	for i := range g.words {
		safeFree[i] &^= s.hazards[i]
	}
	safeArea, territory, _, _ := s.arenaTerritory(own, opponents, safeFree, cells{})
	head := own.head()
	exits := g.intersect(g.adjacent[head], safeFree)
	for _, rival := range opponents {
		if len(rival.body) >= len(own.body) {
			for word := range g.words {
				exits[word] &^= g.adjacent[rival.head()][word]
			}
		}
	}
	margin := s.royaleMargin(head)
	marginWeight := 1.0
	if untilShrink > 0 && untilShrink <= 4 {
		marginWeight = 3
	}
	hunger := 0.2 + float64(max(0, 65-own.health))/18
	score := 0.85*float64(territory) + 0.2*float64(area) + 0.95*float64(safeArea) +
		0.4*float64(own.health) + 3*float64(min(20, len(own.body))) - 12*float64(len(opponents)) +
		marginWeight*float64(margin) - hunger*float64(min(foodCost, 35)) -
		4*float64(max(0, len(own.body)+1-area))
	if !g.wrapped || g.any(s.hazards) {
		score -= marginWeight * float64(5*max(0, 2-margin))
	}
	score -= 10 * float64(max(0, 2-g.count(exits)))
	if g.any(food) && foodCost > own.health {
		score -= 2 * float64(max(0, 42-own.health))
	}
	if len(opponents) == 1 {
		rival := opponents[0]
		score -= 0.35*float64(rival.health) + 2.5*float64(len(rival.body))
	}
	if s.hazards.has(head) {
		switch {
		case safeCost <= own.health:
			score -= float64(safeCost) + 0.8*float64(max(0, 25-(own.health-safeCost)))
		case foodCost <= own.health:
			score -= 35
		default:
			score -= 75
		}
	}
	return score
}

func (s *solver) royaleMargin(head int) int {
	if s.hazards.has(head) {
		return 0
	}
	margin := max(s.grid.width, s.grid.height)
	for direction := range 4 {
		distance := 0
		for cell := s.grid.neighbors[head][direction]; cell >= 0 && !s.hazards.has(cell) && distance < margin; cell = s.grid.neighbors[cell][direction] {
			distance++
		}
		margin = min(margin, distance)
	}
	return margin
}
