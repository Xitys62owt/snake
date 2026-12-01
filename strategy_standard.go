package main

import "math/bits"

type arenaEvaluation func(*snakeState, []*snakeState, cells) float64

func (s *solver) chooseArena(own *snakeState, opponents []*snakeState, food cells, evaluate arenaEvaluation, limit int) (int, int) {
	direction := s.fallback(own, opponents, food)
	if len(opponents) == 0 || len(opponents) > 3 {
		return direction, 0
	}
	completed := 0
	for depth := 1; depth <= limit; depth++ {
		score, next, ok := s.searchArena(own, opponents, food, evaluate, depth, 0, direction, -infinity)
		if !ok {
			break
		}
		direction, completed = next, depth
		if score >= winScore-float64(depth) || score <= -winScore+float64(depth) {
			break
		}
	}
	return direction, completed
}

func (s *solver) searchArena(own *snakeState, opponents []*snakeState, food cells, evaluate arenaEvaluation, depth, ply, preferred int, alpha float64) (float64, int, bool) {
	if s.expired() {
		return 0, 0, false
	}
	ours := s.options(own, food)
	for i := range ours.count {
		if ours.options[i].direction == preferred {
			ours.options[0], ours.options[i] = ours.options[i], ours.options[0]
			break
		}
	}
	var choices [3]moves
	for i, rival := range opponents {
		choices[i] = s.options(rival, food)
	}
	best, direction := -infinity, ours.options[0].direction
	var joint [4]motion
	for _, move := range ours.options[:ours.count] {
		joint[0] = move
		cost := s.rootMoveCost(ply, move.direction)
		bound := adjustPositionalScore(max(alpha, best), cost)
		worst, ok := s.searchReplies(joint[:len(opponents)+1], choices[:len(opponents)], food, evaluate, depth, ply, bound)
		if !ok {
			return 0, 0, false
		}
		worst = adjustPositionalScore(worst, -cost)
		if worst > best {
			best, direction = worst, move.direction
		}
		if best == float64(winScore-ply) {
			break
		}
	}
	return best, direction, true
}

func (s *solver) searchReplies(joint []motion, choices []moves, food cells, evaluate arenaEvaluation, depth, ply int, alpha float64) (float64, bool) {
	if len(choices) == 0 {
		if s.expired() {
			return 0, false
		}
		own, rivals, count := s.resolveArena(joint, &food)
		switch {
		case own == nil && count == 0:
			return drawScore, true
		case own == nil:
			return float64(-winScore + ply), true
		case count == 0:
			return float64(winScore - ply), true
		case depth == 1:
			return evaluate(own, rivals[:count], food), true
		default:
			value, _, ok := s.searchArena(own, rivals[:count], food, evaluate, depth-1, ply+1, -1, alpha)
			return value, ok
		}
	}
	worst := infinity
	choice := choices[0]
	for _, reply := range choice.options[:choice.count] {
		joint[len(joint)-len(choices)] = reply
		score, ok := s.searchReplies(joint, choices[1:], food, evaluate, depth, ply, alpha)
		if !ok {
			return 0, false
		}
		worst = min(worst, score)
		if worst <= alpha {
			break
		}
	}
	return worst, true
}

func (s *solver) resolveArena(joint []motion, food *cells) (own *snakeState, rivals [3]*snakeState, count int) {
	for i, move := range joint {
		move.removeEatenFood(food)
		if move.next == nil {
			continue
		}
		head := move.next.head()
		alive := true
		for j, other := range joint {
			if other.blocks(head) || i != j && other.next != nil && other.next.head() == head && len(other.next.body) >= len(move.next.body) {
				alive = false
				break
			}
		}
		if !alive {
			continue
		}
		next := move.next
		if s.constrictor {
			next = s.grow(next)
		}
		if i == 0 {
			own = next
		} else {
			rivals[count] = next
			count++
		}
	}
	return
}

func (s *solver) arenaFree(own *snakeState, opponents []*snakeState, permanent bool) cells {
	free := s.grid.full
	for _, rival := range opponents {
		for i := range s.grid.words {
			free[i] &^= rival.remaining[i]
		}
		if permanent {
			free.remove(rival.tail())
		}
	}
	for i := range s.grid.words {
		free[i] &^= own.remaining[i]
	}
	if permanent {
		free.remove(own.tail())
	}
	return free
}

func (g *grid) arenaReach(start int, free, food cells) (seen cells, area, distance int) {
	var frontier cells
	frontier.add(start)
	seen = frontier
	distance = g.size + 1
	for step, count := 0, 1; count > 0; step++ {
		area += count
		if distance > g.size && g.any(g.intersect(frontier, food)) {
			distance = step
		}
		frontier, count = g.advance(frontier, &free, &seen)
	}
	return seen, area, distance
}

func (s *solver) arenaTerritory(own *snakeState, opponents []*snakeState, free, food cells) (area, territory, foodDistance, nearest int) {
	g := s.grid
	var layer, claimed cells
	layer.add(own.head())
	seen := layer
	var rivalLayers, rivalSeen [3]cells
	for i, rival := range opponents {
		rivalLayers[i].add(rival.head())
		rivalSeen[i] = rivalLayers[i]
	}
	foodDistance, nearest = g.size+1, g.size+1
	for distance, count := 0, 1; count > 0; distance++ {
		area += count
		var reachFood uint64
		for word := range g.words {
			ours := layer[word] &^ claimed[word]
			for i, rival := range opponents {
				if len(rival.body) >= len(own.body) {
					ours &^= rivalLayers[i][word]
				}
			}
			territory += bits.OnesCount64(ours)
			reachFood |= ours & food[word]
			claimed[word] |= layer[word]
			for i := range opponents {
				claimed[word] |= rivalLayers[i][word]
			}
		}
		if reachFood != 0 && foodDistance > g.size {
			foodDistance = distance
		}
		if nearest > g.size && g.any(g.intersect(layer, food)) {
			nearest = distance
		}
		layer, count = g.advance(layer, &free, &seen)
		for i := range opponents {
			rivalLayers[i], _ = g.advance(rivalLayers[i], &free, &rivalSeen[i])
		}
	}
	return
}

func (s *solver) evaluateStandard(own *snakeState, opponents []*snakeState, food cells) float64 {
	return s.standardScore(own, opponents, food, 0)
}

func (s *solver) standardHasRoomToOpen(own *snakeState, opponents []*snakeState, food cells) bool {
	g := s.grid
	if !g.any(food) || g.wrapped || g.any(s.hazards) {
		return false
	}
	x, y := own.head()%g.width, own.head()/g.width
	for _, rival := range opponents {
		dx, dy := x-rival.head()%g.width, y-rival.head()/g.width
		if max(dx, -dx)+max(dy, -dy) < 6 {
			return false
		}
	}
	return true
}

func (s *solver) standardScore(own *snakeState, opponents []*snakeState, food cells, initialLength int) float64 {
	g := s.grid
	free := s.arenaFree(own, opponents, false)
	area, territory, distance, nearest := s.arenaTerritory(own, opponents, free, food)
	exits := g.intersect(g.adjacent[own.head()], free)
	longest := 0
	for _, rival := range opponents {
		longest = max(longest, len(rival.body))
		if len(rival.body) >= len(own.body) {
			for i := range g.words {
				exits[i] &^= g.adjacent[rival.head()][i]
			}
		}
	}
	hunger := float64(max(0, 70-own.health)) / 12
	foodScore := -hunger * float64(min(24, min(distance, nearest+3)))
	exitCount := g.count(exits)
	if initialLength > 0 && exitCount >= 2 && territory >= len(own.body)+2 {
		growth := min(2, max(0, len(own.body)-initialLength))
		foodScore += 36*float64(growth) + float64((2-growth)*4*max(0, 4-distance))
	}
	return 1.4*float64(territory) + 0.3*float64(area) + 5*float64(exitCount) +
		4*float64(max(-8, min(8, len(own.body)-longest))) - 14*float64(len(opponents)) + foodScore +
		s.condition(own, area, nearest, g.any(food))
}
