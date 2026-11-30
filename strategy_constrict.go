package main

func (g *grid) constrictPath(head int, free cells) int {
	longest := 0
	for _, next := range g.neighbors[head] {
		if next < 0 || !free.has(next) {
			continue
		}
		region, area, _ := g.arenaReach(next, free, cells{})
		length := area
		if area <= 10 {
			length = 1 + g.exactConstrictPath(next, region)
		} else if !g.wrapped {
			light := g.count(g.intersect(region, g.checker))
			start, other := area-light, light
			if g.checker.has(next) {
				start, other = light, area-light
			}
			length = min(2*start, 2*other+1)
		}
		longest = max(longest, length)
	}
	return longest
}

func (g *grid) exactConstrictPath(head int, remaining cells) int {
	remaining.remove(head)
	longest := 0
	for _, next := range g.neighbors[head] {
		if next >= 0 && remaining.has(next) {
			longest = max(longest, 1+g.exactConstrictPath(next, remaining))
		}
	}
	return longest
}

func (s *solver) evaluateConstrict(own *snakeState, opponents []*snakeState, _ cells) float64 {
	g := s.grid
	free := s.arenaFree(own, opponents, true)
	_, territory, _, _ := s.arenaTerritory(own, opponents, free, cells{})
	path := g.constrictPath(own.head(), free)
	rivalPath := 0
	for _, rival := range opponents {
		rivalPath = max(rivalPath, g.constrictPath(rival.head(), free))
	}
	return 3.0*float64(path-rivalPath) + 1.7*float64(territory) + 4*float64(path) - 10*float64(len(opponents))
}
