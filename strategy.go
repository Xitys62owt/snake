package main

import (
	"context"
	"math"
	"math/bits"
	"slices"
	"time"
)

const winScore = 10000
const drawScore = -50
const infinity = 1e9
const maximumDepth = 14
const pocketDepth = 24
const pocketArea = 12
const wallExitPenalty = 64
const wallThreatRange = 7
const growthFoodHorizon = 7

var directions = [4]string{"up", "right", "down", "left"}

type snakeState struct {
	id        uint32
	body      []int
	health    int
	remaining cells
	sameHash  *snakeState
}

func (s *snakeState) head() int { return s.body[0] }
func (s *snakeState) tail() int { return s.body[len(s.body)-1] }

type motion struct {
	direction      int
	next, previous *snakeState
	ate            bool
}

func (m motion) blocks(cell int) bool {
	return m.next != nil && (m.previous.remaining.has(cell) || (m.ate && len(m.previous.body) == 1 && m.next.head() == cell))
}

func (m motion) removeEatenFood(food *cells) {
	if m.ate {
		food.remove(m.next.head())
	}
}

type moves struct {
	options [4]motion
	count   int
}

type movesKey struct {
	snake uint32
	food  cells
}
type stateKey struct {
	first, second uint32
	food          cells
}
type searchKey struct {
	stateKey
	depth, ply int
}
type bound uint8

const (
	exact bound = iota
	lower
	upper
)

type entry struct {
	value     float64
	direction int
	bound     bound
}

type solver struct {
	grid             *grid
	hazards          cells
	hazardDamage     int
	constrictor      bool
	tailWeight       float64
	duelEvaluation   arenaEvaluation
	rootWallPenalty  [4]float64
	prioritizeGrowth bool
	deadline         time.Time
	done             <-chan struct{}
	snakes           map[uint64]*snakeState
	nextID           uint32
	movement         map[movesKey]moves
	evaluated        map[stateKey]float64
	searched         map[searchKey]entry
}

func newSolver(g *grid, hazards cells, damage int, constrictor bool, tailWeight float64, ctx context.Context, deadline time.Time) *solver {
	if constrictor {
		tailWeight = 0
	}
	return &solver{grid: g, hazards: hazards, hazardDamage: damage, constrictor: constrictor, tailWeight: tailWeight,
		deadline: deadline, done: ctx.Done(), snakes: make(map[uint64]*snakeState), movement: make(map[movesKey]moves),
		evaluated: make(map[stateKey]float64), searched: make(map[searchKey]entry),
	}
}

func (s *solver) intern(body []int, health int) *snakeState {
	const prime uint64 = 1099511628211
	hash := (uint64(14695981039346656037) ^ uint64(health)) * prime
	for _, p := range body {
		hash = (hash ^ uint64(p+1)) * prime
	}
	for existing := s.snakes[hash]; existing != nil; existing = existing.sameHash {
		if existing.health == health && slices.Equal(existing.body, body) {
			return existing
		}
	}
	s.nextID++
	state := &snakeState{id: s.nextID, body: body, health: health, sameHash: s.snakes[hash]}
	for _, p := range body[:len(body)-1] {
		state.remaining.add(p)
	}
	s.snakes[hash] = state
	return state
}

func (s *solver) options(snake *snakeState, food cells) (result moves) {
	g := s.grid
	key := movesKey{snake.id, g.intersect(food, g.adjacent[snake.head()])}
	if cached, found := s.movement[key]; found {
		return cached
	}
	dead := -1
	for direction, cell := range g.neighbors[snake.head()] {
		if cell < 0 {
			dead = direction
			continue
		}
		ate := food.has(cell)
		health := snake.health - 1
		if ate {
			health = 100
		} else if s.hazards.has(cell) {
			health -= s.hazardDamage
		}
		if health <= 0 {
			dead = direction
			continue
		}
		length := len(snake.body)
		if ate {
			length++
		}
		body := make([]int, length)
		body[0] = cell
		copy(body[1:], snake.body[:len(snake.body)-1])
		if ate {
			body[length-1] = body[length-2]
		}
		result.options[result.count] = motion{direction, s.intern(body, health), snake, ate}
		result.count++
	}
	if dead >= 0 {
		result.options[result.count].direction = dead
		result.count++
	}
	s.movement[key] = result
	return result
}

func (s *solver) grow(snake *snakeState) *snakeState {
	if snake == nil {
		return nil
	}
	body := snake.body
	if len(body) == 1 || body[len(body)-2] != snake.tail() {
		body = append(slices.Clone(body), snake.tail())
	}
	return s.intern(body, 100)
}

func (s *solver) resolve(first, second motion) (*snakeState, *snakeState) {
	a, b := first.next, second.next
	aAlive := a != nil && !first.blocks(a.head()) && !second.blocks(a.head())
	bAlive := b != nil && !first.blocks(b.head()) && !second.blocks(b.head())
	if a != nil && b != nil && a.head() == b.head() {
		aAlive = aAlive && len(a.body) > len(b.body)
		bAlive = bAlive && len(b.body) > len(a.body)
	}
	if !aAlive {
		a = nil
	}
	if !bAlive {
		b = nil
	}
	if s.constrictor {
		a, b = s.grow(a), s.grow(b)
	}
	return a, b
}

func (s *solver) freeFor(snake *snakeState, free, food cells) cells {
	if snake.health <= s.hazardDamage+1 {
		for i := range s.grid.words {
			free[i] &^= s.hazards[i] &^ food[i]
		}
	}
	return free
}

func (s *solver) pursuit(snake *snakeState) float64 {
	if s.tailWeight == 0 || snake.health <= 20 {
		return 0
	}
	return s.tailWeight * min(1, float64(snake.health-20)/30)
}

func (s *solver) escapeRisk(snake *snakeState, region cells, territory int) float64 {
	if !s.grid.wrapped {
		light := s.grid.count(s.grid.intersect(region, s.grid.checker))
		territory = min(territory, 2*min(light, territory-light)+1)
	}
	shortage := float64(max(0, len(snake.body)+4-territory))
	if !s.constrictor && region.has(snake.tail()) {
		return 1.5 * shortage
	}
	return 4 * shortage
}

func (s *solver) condition(snake *snakeState, area, foodDistance int, hasFood bool) float64 {
	score := -float64(min(100, max(0, len(snake.body)+2-area)*6))
	if !s.constrictor {
		score -= 1.7 * float64(max(0, 45-snake.health))
		if hasFood {
			score -= float64(min(32, foodDistance)) * (0.45 + float64(max(0, 36-snake.health))*0.055)
			if foodDistance > snake.health {
				score -= 35
			}
		}
	}
	if s.hazards.has(snake.head()) {
		score -= float64(s.hazardDamage) * 0.45
	}
	return score
}

func (s *solver) evaluate(a, b *snakeState, food cells) float64 {
	key := stateKey{a.id, b.id, food}
	if value, found := s.evaluated[key]; found {
		return value
	}
	if s.duelEvaluation != nil {
		score := s.duelEvaluation(a, []*snakeState{b}, food)
		s.evaluated[key] = score
		return score
	}
	g := s.grid
	var free cells
	for i := range g.words {
		free[i] = g.full[i] &^ (a.remaining[i] | b.remaining[i])
	}
	aFree, bFree := s.freeFor(a, free, food), s.freeFor(b, free, food)
	var aLayer, bLayer, aRegion, bRegion, claimed, tailTarget cells
	aLayer.add(a.head())
	bLayer.add(b.head())
	aSeen, bSeen := aLayer, bLayer
	aCount, bCount := 1, 1
	aSize, bSize, aExits, bExits := 0, 0, 0, 0
	aFood, bFood := g.size+1, g.size+1
	aGrowthFood, bGrowthFood := growthFoodHorizon, growthFoodHorizon
	hasFood := g.any(food)
	trackGrowthFood := s.prioritizeGrowth && hasFood
	difference := len(a.body) - len(b.body)
	tailWeight, tailBonus := s.pursuit(a), 0.0
	if tailWeight > 0 {
		if free.has(b.tail()) {
			tailTarget.add(b.tail())
		} else {
			tailTarget = g.intersect(g.adjacent[b.tail()], free)
		}
	}
	for distance := 0; aCount > 0 || bCount > 0; distance++ {
		aSize += aCount
		bSize += bCount
		var aFoodHit, bFoodHit, aGrowthHit, bGrowthHit, tailHit uint64
		for i := range g.words {
			x, y := aLayer[i]&^claimed[i], bLayer[i]&^claimed[i]
			aClaim, bClaim := x, y
			if difference <= 0 {
				aClaim &^= y
			}
			if difference >= 0 {
				bClaim &^= x
			}
			aRegion[i] |= aClaim
			bRegion[i] |= bClaim
			if trackGrowthFood && distance < growthFoodHorizon {
				aGrowthHit |= aClaim & food[i]
				bGrowthHit |= bClaim & food[i]
			}
			claimed[i] |= aLayer[i] | bLayer[i]
			aFoodHit |= aLayer[i] & food[i]
			bFoodHit |= bLayer[i] & food[i]
			tailHit |= aLayer[i] & tailTarget[i]
			if distance == 1 {
				if difference <= 0 {
					aExits += bits.OnesCount64(aLayer[i] &^ bLayer[i])
				} else {
					aExits += bits.OnesCount64(aLayer[i])
				}
				if difference >= 0 {
					bExits += bits.OnesCount64(bLayer[i] &^ aLayer[i])
				} else {
					bExits += bits.OnesCount64(bLayer[i])
				}
			}
		}
		if aFoodHit != 0 && distance < aFood {
			aFood = distance
		}
		if bFoodHit != 0 && distance < bFood {
			bFood = distance
		}
		if aGrowthHit != 0 && distance < aGrowthFood {
			aGrowthFood = distance
		}
		if bGrowthHit != 0 && distance < bGrowthFood {
			bGrowthFood = distance
		}
		if tailHit != 0 {
			tailBonus = 12 * tailWeight / float64(1+distance)
			tailTarget = cells{}
		}
		if aCount > 0 {
			aLayer, aCount = g.advance(aLayer, &aFree, &aSeen)
		}
		if bCount > 0 {
			bLayer, bCount = g.advance(bLayer, &bFree, &bSeen)
		}
	}
	aTerritory, bTerritory := g.count(aRegion), g.count(bRegion)
	score := 0.9*float64(aTerritory-bTerritory) + 0.16*float64(aSize-bSize) + 3*float64(aExits-bExits) +
		6*float64(max(0, 2-bExits)-max(0, 2-aExits)) + 6*float64(max(-6, min(6, difference))) + 2*float64(difference) +
		s.escapeRisk(b, bRegion, bTerritory) - s.escapeRisk(a, aRegion, aTerritory) +
		s.condition(a, aSize, aFood, hasFood) - s.condition(b, bSize, bFood, hasFood) + tailBonus
	if s.prioritizeGrowth {
		score += 8 * float64(max(-32, min(3, difference)))
		if aExits >= 2 && aTerritory >= len(a.body) {
			score += growthOpportunity(difference, aGrowthFood)
		}
		if bExits >= 2 && bTerritory >= len(b.body) {
			score -= growthOpportunity(-difference, bGrowthFood)
		}
	}
	s.evaluated[key] = score
	return score
}

func growthOpportunity(lead, distance int) float64 {
	return float64(min(3, max(0, 3-lead)) * (growthFoodHorizon - distance))
}

func (s *solver) fallback(own *snakeState, opponents []*snakeState, food cells) int {
	g := s.grid
	var blocked cells
	var threats [maxBoardSide * maxBoardSide]int
	for _, opponent := range opponents {
		for i := range g.words {
			blocked[i] |= opponent.remaining[i]
		}
		moves := s.options(opponent, food)
		for _, m := range moves.options[:moves.count] {
			if m.next != nil {
				threats[m.next.head()] = max(threats[m.next.head()], len(m.next.body))
			}
		}
	}
	best, direction := -infinity, 0
	options := s.options(own, food)
	for _, move := range options.options[:options.count] {
		next := move.next
		if next == nil || blocked.has(next.head()) || move.blocks(next.head()) {
			continue
		}
		var free, frontier cells
		for i := range g.words {
			free[i] = g.full[i] &^ (blocked[i] | next.remaining[i])
		}
		shortExits := g.count(g.intersect(g.adjacent[next.head()], free))
		remainingFood := food
		if move.ate {
			remainingFood.remove(next.head())
		}
		free = s.freeFor(next, free, remainingFood)
		frontier.add(next.head())
		seen := frontier
		area, distanceToFood, n := 0, g.size+1, 1
		for distance := 0; n > 0; distance++ {
			area += n
			if distanceToFood == g.size+1 && g.any(g.intersect(frontier, remainingFood)) {
				distanceToFood = distance
			}
			frontier, n = g.advance(frontier, &free, &seen)
		}
		score := float64(area) + s.condition(next, area, distanceToFood, g.any(remainingFood)) + 2.5*float64(shortExits)
		if threats[next.head()] >= len(next.body) {
			score -= 1000
		}
		if score > best {
			best, direction = score, move.direction
		}
	}
	return direction
}

func (s *solver) duelFallback(own, rival *snakeState, food cells, preferred int) int {
	target := s.grid.neighbors[own.head()][preferred]
	if s.constrictor || len(own.body) >= len(rival.body) || target < 0 || !food.has(target) {
		return preferred
	}
	ours, theirs := s.options(own, food), s.options(rival, food)
	best, direction := -3, preferred
	for _, move := range ours.options[:ours.count] {
		if move.next == nil || move.blocks(move.next.head()) {
			continue
		}
		worst := s.duelMoveExits(move, theirs, food)
		if worst > best || worst == best && move.direction == preferred {
			best, direction = worst, move.direction
		}
	}
	return direction
}

func (s *solver) duelMoveExits(move motion, replies moves, food cells) int {
	win := len(directions) + 1
	worst := win
	for _, reply := range replies.options[:replies.count] {
		nextOwn, nextRival := s.resolve(move, reply)
		switch {
		case nextOwn == nil && nextRival == nil:
			worst = min(worst, -1)
		case nextOwn == nil:
			return -2
		case nextRival != nil:
			nextFood := food
			move.removeEatenFood(&nextFood)
			reply.removeEatenFood(&nextFood)
			worst = min(worst, s.safeNextMoves(nextOwn, nextRival, nextFood))
		}
	}
	return worst
}

func (s *solver) safeNextMoves(own, rival *snakeState, food cells) int {
	ours, theirs := s.options(own, food), s.options(rival, food)
	count := 0
	for _, move := range ours.options[:ours.count] {
		if move.next == nil || move.blocks(move.next.head()) {
			continue
		}
		safe := true
		for _, reply := range theirs.options[:theirs.count] {
			if next, _ := s.resolve(move, reply); next == nil {
				safe = false
				break
			}
		}
		if safe {
			count++
		}
	}
	return count
}

func (s *solver) wallPenalties(own, rival *snakeState, food cells) (penalties [4]float64) {
	g := s.grid
	if g.wrapped || s.constrictor || own.health < 45 || len(own.body) >= len(rival.body) {
		return
	}
	margin := func(cell int) int {
		x, y := cell%g.width, cell/g.width
		return min(x, y, g.width-1-x, g.height-1-y)
	}
	if margin(own.head()) > 3 {
		return
	}
	ours, theirs := s.options(own, food), s.options(rival, food)
	rivalX, rivalY := rival.head()%g.width, rival.head()/g.width
	var exits [4]int
	var nearWall [4]bool
	best := 0
	for _, move := range ours.options[:ours.count] {
		if move.next == nil || move.blocks(move.next.head()) {
			continue
		}
		count := s.duelMoveExits(move, theirs, food)
		exits[move.direction] = count
		target := move.next.head()
		dx, dy := target%g.width-rivalX, target/g.width-rivalY
		nearWall[move.direction] = margin(target) <= 2 && max(dx, -dx)+max(dy, -dy) <= wallThreatRange
		best = max(best, count)
	}
	for dir, count := range exits {
		if nearWall[dir] && count >= 0 {
			penalties[dir] = wallExitPenalty * float64(best-count)
		}
	}
	return
}

func (s *solver) tailEntry(a, b *snakeState, own, rival []motion) int {
	if s.pursuit(a) == 0 || b.remaining.has(b.tail()) {
		return -1
	}
	for _, move := range own {
		if move.next == nil || move.next.head() != b.tail() {
			continue
		}
		for _, reply := range rival {
			if next, _ := s.resolve(move, reply); next == nil {
				return -1
			}
		}
		return move.direction
	}
	return -1
}

func (s *solver) expired() bool {
	select {
	case <-s.done:
		return true
	default:
		return !time.Now().Before(s.deadline)
	}
}

func (s *solver) search(a, b *snakeState, food cells, depth, ply, preferred int, lowerBound, upperBound float64) (float64, int, bool) {
	if s.expired() {
		return 0, 0, false
	}
	key := searchKey{stateKey{a.id, b.id, food}, depth, ply}
	if ply > 0 {
		if cached, found := s.searched[key]; found {
			if cached.bound == exact || cached.bound == lower && cached.value >= upperBound || cached.bound == upper && cached.value <= lowerBound {
				return cached.value, cached.direction, true
			}
			if cached.bound == lower {
				preferred = cached.direction
			}
		}
		previous := key
		previous.depth--
		if cached, found := s.searched[previous]; preferred < 0 && found && cached.bound != upper {
			preferred = cached.direction
		}
	}
	ours, theirs := s.options(a, food), s.options(b, food)
	own, rival := ours.options[:ours.count], theirs.options[:theirs.count]
	tailDirection := -1
	if ply == 0 {
		tailDirection = s.tailEntry(a, b, own, rival)
	}
	if preferred >= 0 || tailDirection >= 0 {
		priority := func(move motion) int {
			if move.direction == tailDirection {
				return 0
			}
			if move.direction == preferred {
				return 1
			}
			return 2
		}
		for n := 1; n < len(own); n++ {
			for i := n; i > 0 && priority(own[i]) < priority(own[i-1]); i-- {
				own[i], own[i-1] = own[i-1], own[i]
			}
		}
	}
	best, direction := -infinity, own[0].direction
	for _, move := range own {
		alpha, worst := max(lowerBound, best), infinity
		penalty := 0.0
		if ply == 0 {
			penalty = s.rootWallPenalty[move.direction]
			if math.Abs(alpha) < winScore/2 {
				alpha += penalty
			}
		}
		for _, reply := range rival {
			if s.expired() {
				return 0, 0, false
			}
			nextA, nextB := s.resolve(move, reply)
			var score float64
			switch {
			case nextA == nil && nextB == nil:
				score = drawScore
			case nextB == nil:
				score = float64(winScore - ply)
			case nextA == nil:
				score = float64(-winScore + ply)
			default:
				nextFood := food
				move.removeEatenFood(&nextFood)
				reply.removeEatenFood(&nextFood)
				if depth == 1 {
					score = s.evaluate(nextA, nextB, nextFood)
				} else {
					var complete bool
					score, _, complete = s.search(nextA, nextB, nextFood, depth-1, ply+1, -1, alpha, min(worst, upperBound))
					if !complete {
						return 0, 0, false
					}
				}
			}
			worst = min(worst, score)
			if worst <= alpha {
				break
			}
		}
		if move.direction == tailDirection && math.Abs(worst) < winScore/2 && worst != drawScore {
			worst += 10 * s.pursuit(a)
		}
		if penalty != 0 && math.Abs(worst) < winScore/2 {
			worst -= penalty
		}
		if worst > best {
			best, direction = worst, move.direction
		}
		if best >= float64(winScore-ply) || best >= upperBound {
			break
		}
	}
	if ply > 0 {
		kind := exact
		if best <= lowerBound {
			kind = upper
		} else if best >= upperBound {
			kind = lower
		}
		s.searched[key] = entry{best, direction, kind}
	}
	return best, direction, true
}

func (s *solver) lastChance(a, b *snakeState, food cells, preferred int) int {
	ours, theirs := s.options(a, food), s.options(b, food)
	bestDirection, bestCount := preferred, 0
	for _, move := range ours.options[:ours.count] {
		if move.next == nil {
			continue
		}
		count := 0
		for _, reply := range theirs.options[:theirs.count] {
			nextA, nextB := s.resolve(move, reply)
			if nextA == nil {
				continue
			}
			if nextB == nil {
				count++
				continue
			}
			nextFood := food
			move.removeEatenFood(&nextFood)
			reply.removeEatenFood(&nextFood)
			score, _, complete := s.search(nextA, nextB, nextFood, 1, 1, -1, -infinity, infinity)
			if !complete {
				return preferred
			}
			if score > -winScore+1 {
				count++
			}
		}
		if count > bestCount || count == bestCount && move.direction == preferred {
			bestDirection, bestCount = move.direction, count
		}
	}
	return bestDirection
}

func (s *solver) searchDepth(a, b *snakeState, food cells) int {
	ours, theirs := s.options(a, food), s.options(b, food)
	safe := 0
	for _, move := range ours.options[:ours.count] {
		if move.next == nil {
			continue
		}
		survives := true
		for _, reply := range theirs.options[:theirs.count] {
			if next, _ := s.resolve(move, reply); next == nil {
				survives = false
				break
			}
		}
		if survives {
			safe++
		}
	}
	if safe < 2 {
		return maximumDepth
	}
	g := s.grid
	var free cells
	for i := range g.words {
		free[i] = g.full[i] &^ (a.remaining[i] | b.remaining[i])
	}
	for _, head := range [2]int{a.head(), b.head()} {
		var frontier cells
		frontier.add(head)
		seen := frontier
		total := 1
		for total <= pocketArea {
			var count int
			frontier, count = g.advance(frontier, &free, &seen)
			if count == 0 {
				return pocketDepth
			}
			total += count
		}
	}
	return maximumDepth
}

func (s *solver) choose(own *snakeState, opponents []*snakeState, food cells) (direction, completedDepth int) {
	direction = s.fallback(own, opponents, food)
	if len(opponents) != 1 || s.expired() {
		return direction, 0
	}
	rival := opponents[0]
	limit := s.searchDepth(own, rival, food)
	for depth := 1; depth <= limit; depth++ {
		score, next, complete := s.search(own, rival, food, depth, 0, direction, -infinity, infinity)
		if !complete {
			break
		}
		direction, completedDepth = next, depth
		if depth == 1 && score == -winScore {
			return s.lastChance(own, rival, food, direction), depth
		}
		if math.Abs(score) >= float64(winScore-depth) {
			break
		}
	}
	return direction, completedDepth
}

func (s *solver) chooseDuel(own *snakeState, opponents []*snakeState, food cells) (int, int) {
	s.prioritizeGrowth = len(opponents) == 1 && !s.constrictor && len(own.body)+1 < len(opponents[0].body)
	if len(opponents) == 1 && s.tailWeight == 0 && !s.expired() {
		s.rootWallPenalty = s.wallPenalties(own, opponents[0], food)
	}
	return s.choose(own, opponents, food)
}
