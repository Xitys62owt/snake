package main

func (s *solver) royaleReach(own *snakeState, free, food cells) (area, foodCost int) {
	g := s.grid
	var pending [101]cells
	pending[0].add(own.head())
	seen := pending[0]
	foodCost = len(pending)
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
	_, territory, _, _ := s.arenaTerritory(own, opponents, free, cells{})
	area, foodCost := s.royaleReach(own, free, food)
	safeFree := free
	for i := range g.words {
		safeFree[i] &^= s.hazards[i]
	}
	_, safeArea, _ := g.arenaReach(own.head(), safeFree, cells{})
	head := own.head()
	margin := s.royaleMargin(head)
	marginWeight := 1.0
	if untilShrink > 0 && untilShrink <= 4 {
		marginWeight = 3
	}
	hunger := 0.2 + float64(max(0, 65-own.health))/18
	score := 0.85*float64(territory) + 0.35*float64(area) + 0.8*float64(safeArea) +
		0.4*float64(own.health) + 3*float64(min(20, len(own.body))) - 12*float64(len(opponents)) +
		marginWeight*float64(margin) - hunger*float64(min(foodCost, 35)) -
		4*float64(max(0, len(own.body)+1-area))
	if g.any(food) && foodCost > own.health {
		score -= 2 * float64(max(0, 42-own.health))
	}
	if len(opponents) == 1 {
		rival := opponents[0]
		score -= 0.35*float64(rival.health) + 2.5*float64(len(rival.body))
	}
	if s.hazards.has(head) {
		score -= 4 + 0.4*float64(s.hazardDamage)
	}
	return score
}

func (s *solver) royaleMargin(head int) int {
	if s.hazards.has(head) || s.grid.wrapped {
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
