package main

import (
	"math/bits"
	"sync"
)

const maxBoardSide = 25
const maskWords = (maxBoardSide*maxBoardSide + 63) / 64

type cells [maskWords]uint64

func (m *cells) add(cell int)     { m[cell/64] |= 1 << (cell % 64) }
func (m *cells) remove(cell int)  { m[cell/64] &^= 1 << (cell % 64) }
func (m cells) has(cell int) bool { return m[cell/64]&(1<<(cell%64)) != 0 }

type grid struct {
	width, height, size, words              int
	wrapped                                 bool
	full, left, right, top, bottom, checker cells
	neighbors                               [][4]int
	adjacent                                []cells
}

var grids sync.Map

func boardGrid(width, height int, wrapped bool) *grid {
	key := [3]int{width, height, 0}
	if wrapped {
		key[2] = 1
	}
	if existing, found := grids.Load(key); found {
		return existing.(*grid)
	}
	g := &grid{
		width: width, height: height, size: width * height, words: (width*height + 63) / 64,
		wrapped: wrapped, neighbors: make([][4]int, width*height), adjacent: make([]cells, width*height),
	}
	steps := [4][2]int{{0, 1}, {1, 0}, {0, -1}, {-1, 0}}
	for p := range g.size {
		x, y := p%width, p/width
		g.full.add(p)
		if x == 0 {
			g.left.add(p)
		}
		if x == width-1 {
			g.right.add(p)
		}
		if y == 0 {
			g.bottom.add(p)
		}
		if y == height-1 {
			g.top.add(p)
		}
		if (x+y)%2 == 0 {
			g.checker.add(p)
		}
		for direction, step := range steps {
			nx, ny := x+step[0], y+step[1]
			if wrapped {
				nx, ny = (nx+width)%width, (ny+height)%height
			}
			if nx < 0 || nx >= width || ny < 0 || ny >= height {
				g.neighbors[p][direction] = -1
			} else {
				q := ny*width + nx
				g.neighbors[p][direction] = q
				g.adjacent[p].add(q)
			}
		}
	}
	actual, _ := grids.LoadOrStore(key, g)
	return actual.(*grid)
}

func (g *grid) intersect(a, b cells) (result cells) {
	for i := range g.words {
		result[i] = a[i] & b[i]
	}
	return
}

func (g *grid) count(a cells) (result int) {
	for i := range g.words {
		result += bits.OnesCount64(a[i])
	}
	return
}

func (g *grid) any(a cells) bool {
	for i := range g.words {
		if a[i] != 0 {
			return true
		}
	}
	return false
}

func (g *grid) shiftInto(result *cells, from, sourceMask cells, distance int) {
	for i := range g.words {
		word := from[i] & sourceMask[i]
		if word == 0 {
			continue
		}
		if distance >= 0 {
			at, shift := i+distance/64, uint(distance%64)
			if at < g.words {
				result[at] |= word << shift
			}
			if shift != 0 && at+1 < g.words {
				result[at+1] |= word >> (64 - shift)
			}
		} else {
			at, shift := i+distance/64, uint(-distance%64)
			if at >= 0 {
				result[at] |= word >> shift
			}
			if shift != 0 && at > 0 {
				result[at-1] |= word << (64 - shift)
			}
		}
	}
}

func (g *grid) advance(frontier cells, free, seen *cells) (next cells, count int) {
	if !g.wrapped && g.words <= 2 {
		lo, hi := frontier[0], frontier[1]
		eastLo, eastHi := lo&^g.right[0], hi&^g.right[1]
		westLo, westHi := lo&^g.left[0], hi&^g.left[1]
		width := uint(g.width)
		next[0] = (eastLo<<1 | westLo>>1 | westHi<<63 | lo<<width | lo>>width | hi<<(64-width)) & free[0] &^ seen[0]
		next[1] = (eastHi<<1 | eastLo>>63 | westHi>>1 | hi<<width | hi>>width | lo>>(64-width)) & free[1] &^ seen[1]
		seen[0] |= next[0]
		seen[1] |= next[1]
		return next, bits.OnesCount64(next[0]) + bits.OnesCount64(next[1])
	}
	var east, west cells
	for i := range g.words {
		east[i], west[i] = g.full[i]&^g.right[i], g.full[i]&^g.left[i]
	}
	g.shiftInto(&next, frontier, east, 1)
	g.shiftInto(&next, frontier, west, -1)
	g.shiftInto(&next, frontier, g.full, g.width)
	g.shiftInto(&next, frontier, g.full, -g.width)
	if g.wrapped {
		g.shiftInto(&next, frontier, g.right, 1-g.width)
		g.shiftInto(&next, frontier, g.left, g.width-1)
		g.shiftInto(&next, frontier, g.top, -g.width*(g.height-1))
		g.shiftInto(&next, frontier, g.bottom, g.width*(g.height-1))
	}
	for i := range g.words {
		next[i] = next[i] & free[i] &^ seen[i]
		seen[i] |= next[i]
		count += bits.OnesCount64(next[i])
	}
	return
}
