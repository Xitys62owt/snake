package main

import "slices"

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

const constrictPlayers = 4

func (s *solver) constrictStraightBlocked(own *snakeState, opponents []*snakeState) bool {
	if len(own.body) < 2 || own.head() == own.body[1] {
		return false
	}
	for direction, cell := range s.grid.neighbors[own.body[1]] {
		if cell == own.head() {
			next := s.grid.neighbors[cell][direction]
			return next < 0 || !s.arenaFree(own, opponents, true).has(next)
		}
	}
	return false
}

func (s *solver) constrictValidateMove(own *snakeState, opponents []*snakeState, direction int) int {
	next := s.grid.neighbors[own.head()][direction]
	if next >= 0 && s.arenaFree(own, opponents, true).has(next) {
		return direction
	}
	return s.constrictQuickMove(own, opponents)
}

func (s *solver) constrictQuickMove(own *snakeState, opponents []*snakeState) int {
	g := s.grid
	neighbors := s.grid.neighbors[own.head()]
	free := s.arenaFree(own, opponents, true)
	costs := s.constrictRepeatCosts(own.head(), free)
	var threats cells
	for _, rival := range opponents {
		if len(rival.body) >= len(own.body) {
			for word := range g.words {
				threats[word] |= g.adjacent[rival.head()][word]
			}
		}
	}
	direction, best := 0, -infinity
	for dir, cell := range neighbors {
		if cell < 0 {
			continue
		}
		score := -2.0 * winScore
		if free.has(cell) {
			_, room, _ := g.arenaReach(cell, free, cells{})
			exits := g.count(g.intersect(g.adjacent[cell], free))
			score = float64(room+5*exits) - costs[dir]
			if threats.has(cell) {
				score -= winScore
			}
		}
		if score > best {
			direction, best = dir, score
		}
	}
	return direction
}

func (s *solver) constrictRepeatCosts(head int, free cells) [4]float64 {
	var costs [4]float64
	for dir, cell := range s.grid.neighbors[head] {
		if cell >= 0 && free.has(cell) {
			if next := s.grid.neighbors[cell][dir]; next < 0 || !free.has(next) {
				costs[dir] = 12
			}
		}
	}
	return costs
}

type constrictBoard struct {
	heads   [constrictPlayers]int
	lengths [constrictPlayers]int
	bodies  [constrictPlayers]cells
	// Each extra stacked tail segment delays growth by one turn.
	stacked [constrictPlayers]int
}

func (s *solver) chooseConstrict(own *snakeState, opponents []*snakeState) (int, int) {
	if len(opponents) >= constrictPlayers {
		return s.constrictQuickMove(own, opponents), 0
	}
	s.rootMoveCosts = s.constrictRepeatCosts(own.head(), s.arenaFree(own, opponents, true))
	board := constrictBoard{heads: [constrictPlayers]int{-1, -1, -1, -1}}
	for i, snake := range append([]*snakeState{own}, opponents...) {
		n := len(snake.body)
		if n < 3 || snake.tail() != snake.body[n-2] {
			return s.chooseArena(own, opponents, cells{}, s.evaluateConstrictBodies, 2)
		}
		board.heads[i], board.lengths[i] = snake.head(), n
		board.bodies[i] = snake.remaining
		board.bodies[i].add(snake.tail())
		for j := n - 3; j >= 0 && snake.body[j] == snake.tail(); j-- {
			board.stacked[i]++
		}
	}
	free := board.free(s.grid)
	direction, best := 0, -infinity
	for dir, cell := range s.grid.neighbors[own.head()] {
		if cell < 0 || !free.has(cell) {
			continue
		}
		moved := board
		moved.heads[0] = cell
		moved.bodies[0].add(cell)
		value := moved.evaluate(s.grid) - s.rootMoveCosts[dir]
		for i := 1; i < constrictPlayers; i++ {
			head := board.heads[i]
			if head >= 0 && board.lengths[i] >= board.lengths[0] && s.grid.adjacent[head].has(cell) {
				value -= winScore
				break
			}
		}
		if value > best {
			direction, best = dir, value
		}
	}
	room, _, _ := s.grid.arenaReach(own.head(), free, cells{})
	room.remove(own.head())
	separate := true
	for _, head := range board.heads[1:] {
		if head >= 0 && s.grid.any(s.grid.intersect(s.grid.adjacent[head], room)) {
			separate = false
			break
		}
	}
	if separate && s.grid.any(room) {
		return s.chooseConstrictPath(own.head(), direction, room)
	}
	completed := 0
	for depth := 1; depth <= 8 && !s.expired(); depth++ {
		score, next := s.searchConstrict(board, depth, 0, direction, -infinity, infinity)
		if s.expired() {
			break
		}
		direction, completed = next, depth
		if score >= float64(winScore-depth) || score <= float64(-winScore+depth) {
			break
		}
	}
	return direction, completed
}

type constrictRoute struct {
	head, first, capacity, exits int
	room                         cells
}

func (s *solver) chooseConstrictPath(head, preferred int, room cells) (int, int) {
	const width = 24
	g := s.grid
	paths := make([]constrictRoute, 1, width)
	paths[0] = constrictRoute{head: head, first: preferred, room: room}
	next := make([]constrictRoute, 0, 3*width)
	type routeKey struct {
		head int
		room cells
	}
	seen := make(map[routeKey]struct{}, 3*width)
	direction, completed := preferred, 0
	for depth := 1; len(paths) > 0 && !s.expired(); depth++ {
		next = next[:0]
		clear(seen)
		for _, path := range paths {
			for dir, cell := range g.neighbors[path.head] {
				if cell < 0 || !path.room.has(cell) {
					continue
				}
				region, area, _ := g.arenaReach(cell, path.room, cells{})
				region.remove(cell)
				key := routeKey{cell, region}
				if _, found := seen[key]; found {
					continue
				}
				seen[key] = struct{}{}
				capacity := area
				if !g.wrapped {
					same := g.count(g.intersect(region, g.checker))
					if !g.checker.has(cell) {
						same = area - 1 - same
					}
					capacity = min(2*same+2, 2*(area-1-same)+1)
				}
				first := path.first
				if depth == 1 {
					first = dir
				}
				exits := g.count(g.intersect(g.adjacent[cell], region))
				next = append(next, constrictRoute{cell, first, capacity, exits, region})
			}
			if s.expired() {
				return direction, completed
			}
		}
		if len(next) == 0 {
			break
		}
		slices.SortStableFunc(next, func(a, b constrictRoute) int {
			if a.capacity != b.capacity {
				return b.capacity - a.capacity
			}
			return a.exits - b.exits
		})
		direction, completed = next[0].first, depth
		paths = append(paths[:0], next[:min(width, len(next))]...)
	}
	return direction, completed
}

func (b *constrictBoard) free(g *grid) (free cells) {
	for i := range g.words {
		free[i] = g.full[i] &^ (b.bodies[0][i] | b.bodies[1][i] | b.bodies[2][i] | b.bodies[3][i])
	}
	return
}

func (b constrictBoard) advance(next [constrictPlayers]int) constrictBoard {
	for i, head := range next {
		if head < 0 {
			b.heads[i], b.bodies[i] = -1, cells{}
			continue
		}
		alive := true
		for j, other := range next {
			if i != j && other == head && b.lengths[j] >= b.lengths[i] {
				alive = false
				break
			}
		}
		if !alive {
			b.heads[i], b.bodies[i] = -1, cells{}
			continue
		}
		b.heads[i] = head
		b.bodies[i].add(head)
	}
	for i, head := range b.heads {
		if head >= 0 {
			if b.stacked[i] == 0 {
				b.lengths[i]++
			} else {
				b.stacked[i]--
			}
		}
	}
	return b
}

func (s *solver) searchConstrict(b constrictBoard, depth, ply, preferred int, alpha, beta float64) (float64, int) {
	if s.expired() {
		return 0, preferred
	}
	free := b.free(s.grid)
	var moves [constrictPlayers][4]int
	var counts [constrictPlayers]int
	for i, head := range b.heads {
		if head >= 0 {
			for dir, cell := range s.grid.neighbors[head] {
				if cell >= 0 && free.has(cell) {
					moves[i][counts[i]] = dir
					counts[i]++
				}
			}
		}
		if counts[i] == 0 {
			moves[i][0], counts[i] = -1, 1
		}
	}
	for i, dir := range moves[0][:counts[0]] {
		if dir == preferred {
			moves[0][0], moves[0][i] = dir, moves[0][0]
			break
		}
	}
	best, direction := -infinity, max(0, preferred)
	for _, dir := range moves[0][:counts[0]] {
		var next [constrictPlayers]int
		next[0] = s.constrictTarget(b.heads[0], dir)
		cost := s.rootMoveCost(ply, max(0, dir))
		bound := adjustPositionalScore(max(alpha, best), cost)
		score := s.constrictReplies(&b, &moves, &counts, &next, 1, depth, ply, bound, beta)
		score = adjustPositionalScore(score, -cost)
		if score > best {
			best, direction = score, max(0, dir)
		}
		if best >= beta || best == float64(winScore-ply) || s.expired() {
			break
		}
	}
	return best, direction
}

func (s *solver) constrictTarget(head, direction int) int {
	if direction < 0 {
		return -1
	}
	return s.grid.neighbors[head][direction]
}

func (s *solver) constrictReplies(b *constrictBoard, moves *[constrictPlayers][4]int, counts *[constrictPlayers]int,
	next *[constrictPlayers]int, player, depth, ply int, alpha, beta float64) float64 {
	if player == constrictPlayers {
		if s.expired() {
			return 0
		}
		child := b.advance(*next)
		alive := child.heads[1] >= 0 || child.heads[2] >= 0 || child.heads[3] >= 0
		switch {
		case child.heads[0] < 0 && !alive:
			return drawScore
		case child.heads[0] < 0:
			return float64(-winScore + ply)
		case !alive:
			return float64(winScore - ply)
		case depth == 1:
			return child.evaluate(s.grid)
		default:
			value, _ := s.searchConstrict(child, depth-1, ply+1, -1, alpha, beta)
			return value
		}
	}
	worst := infinity
	for _, dir := range moves[player][:counts[player]] {
		next[player] = s.constrictTarget(b.heads[player], dir)
		worst = min(worst, s.constrictReplies(b, moves, counts, next, player+1, depth, ply, alpha, min(beta, worst)))
		if worst <= alpha || s.expired() {
			break
		}
	}
	return worst
}

func (b *constrictBoard) evaluate(g *grid) float64 {
	open := b.free(g)
	free := open
	var frontier, regions [constrictPlayers]cells
	for i, head := range b.heads {
		if head >= 0 {
			frontier[i].add(head)
		}
	}
	for {
		var reached cells
		for i := range frontier {
			var seen cells
			frontier[i], _ = g.advance(frontier[i], &free, &seen)
			for word := range g.words {
				reached[word] |= frontier[i][word]
			}
		}
		if !g.any(reached) {
			break
		}
		unfiltered := frontier
		for i := range frontier {
			for j := range frontier {
				if i != j && b.lengths[i] <= b.lengths[j] {
					for word := range g.words {
						frontier[i][word] &^= unfiltered[j][word]
					}
				}
			}
			for word := range g.words {
				regions[i][word] |= frontier[i][word]
			}
		}
		for word := range g.words {
			free[word] &^= reached[word]
		}
	}
	path := g.constrictPath(b.heads[0], open)
	rivalPath, rivals := 0, 0
	for _, head := range b.heads[1:] {
		if head >= 0 {
			rivalPath = max(rivalPath, g.constrictPath(head, open))
			rivals++
		}
	}
	territory := g.count(regions[0])
	claimedPath := g.constrictPath(b.heads[0], regions[0])
	return float64(5*path - 3*rivalPath + 2*claimedPath + 2*territory - 12*rivals)
}

func (s *solver) evaluateConstrictBodies(own *snakeState, opponents []*snakeState, _ cells) float64 {
	free := s.arenaFree(own, opponents, true)
	_, territory, _, _ := s.arenaTerritory(own, opponents, free, cells{})
	return float64(5*s.grid.constrictPath(own.head(), free) + territory)
}
