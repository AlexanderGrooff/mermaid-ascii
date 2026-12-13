package graph

import (
	"container/heap"
	"fmt"
	"slices"

	log "github.com/sirupsen/logrus"
)

type priorityQueueItem struct {
	coord    gridCoord
	priority int
	index    int
}

type priorityQueue []*priorityQueueItem

func (pq priorityQueue) Len() int { return len(pq) }

func (pq priorityQueue) Less(i, j int) bool {
	return pq[i].priority < pq[j].priority
}

func (pq priorityQueue) Swap(i, j int) {
	pq[i], pq[j] = pq[j], pq[i]
	pq[i].index = i
	pq[j].index = j
}

func (pq *priorityQueue) Push(x interface{}) {
	n := len(*pq)
	item := x.(*priorityQueueItem)
	item.index = n
	*pq = append(*pq, item)
}

func (pq *priorityQueue) Pop() interface{} {
	old := *pq
	n := len(old)
	item := old[n-1]
	old[n-1] = nil
	item.index = -1
	*pq = old[0 : n-1]
	return item
}

func heuristic(a, b gridCoord) int {
	absX := Abs(a.x - b.x)
	absY := Abs(a.y - b.y)
	if absX == 0 || absY == 0 {
		return absX + absY
	} else {
		// Punish for taking extra corner, we prefer straight (less complex) lines
		return absX + absY + 1
	}
}

func (g *graph) getPath(from gridCoord, to gridCoord) ([]gridCoord, error) {
	pq := &priorityQueue{}
	heap.Init(pq)
	heap.Push(pq, &priorityQueueItem{coord: from, priority: 0})

	costSoFar := map[gridCoord]int{from: 0}
	cameFrom := map[gridCoord]*gridCoord{from: nil}

	directions := []gridCoord{{1, 0}, {-1, 0}, {0, 1}, {0, -1}}

	for pq.Len() > 0 {
		current := heap.Pop(pq).(*priorityQueueItem).coord

		if current.Equals(to) {
			path := []gridCoord{}
			for c := &current; c != nil; c = cameFrom[*c] {
				path = append([]gridCoord{*c}, path...)
			}
			log.Debugf("Found it! path: %v", path)
			return path, nil
		}

		for _, dir := range directions {
			next := gridCoord{x: current.x + dir.x, y: current.y + dir.y}
			if !g.isFreeInGrid(next) && !next.Equals(to) {
				continue
			}

			newCost := costSoFar[current] + 1
			if cost, ok := costSoFar[next]; !ok || newCost < cost {
				costSoFar[next] = newCost
				priority := newCost + heuristic(next, to)
				heap.Push(pq, &priorityQueueItem{coord: next, priority: priority})
				cameFrom[next] = &current
			}
		}
	}

	return nil, fmt.Errorf("no path found")
}

func (g *graph) isFreeInGrid(c gridCoord) bool {
	// We'll fix it later if we overshoot the grid size
	if c.x < 0 || c.y < 0 {
		return false
	}
	return g.grid[c] == nil
}

func (g *graph) drawArrow(from gridCoord, to gridCoord, e *edge) (*drawing, *drawing, *drawing, *drawing, *drawing) {
	if len(e.path) == 0 {
		return nil, nil, nil, nil, nil
	}
	log.Debugf("Drawing arrow from %v to %v with path %v", from, to, e.path)
	dLabel := g.drawArrowLabel(e)
	dPath, linesDrawn, lineDirs := g.drawPath(e)
	dBoxStart := g.drawBoxStart(e, e.stroke)
	skipHead := e.head == headNone
	if skipHead && len(linesDrawn) > 0 {
		// headNone (open links like ---) has no arrowhead glyph to mark the
		// connection at the destination, unlike every other head; touch up
		// the destination box's own border the same way drawBoxStart does
		// for the source, so the join is visible there too.
		dBoxEnd := g.drawBoxEnd(linesDrawn[len(linesDrawn)-1], lineDirs[len(lineDirs)-1], e.stroke)
		dBoxStart = g.mergeDrawings(dBoxStart, drawingCoord{0, 0}, dBoxEnd)
	}
	var dArrowHead *drawing
	if skipHead {
		dArrowHead = copyCanvas(g.drawing)
	} else {
		dArrowHead = g.drawArrowHead(linesDrawn[len(linesDrawn)-1], lineDirs[len(lineDirs)-1], e.head)
	}
	if e.isBidirectional && !skipHead && len(linesDrawn) > 0 {
		dStartArrowHead := g.drawArrowHead(reverseDrawingLine(linesDrawn[0]), lineDirs[0].getOpposite(), e.head)
		dArrowHead = g.mergeDrawings(dArrowHead, drawingCoord{0, 0}, dStartArrowHead)
	}
	dCorners := g.drawCorners(e)
	return dPath, dBoxStart, dArrowHead, dCorners, dLabel
}

func reverseDrawingLine(line []drawingCoord) []drawingCoord {
	if len(line) == 0 {
		return line
	}
	reversed := make([]drawingCoord, len(line))
	for i, coord := range line {
		reversed[len(line)-1-i] = coord
	}
	return reversed
}

func mergePath(path []gridCoord) []gridCoord {
	// If two steps are in the same direction, merge them to one step.
	if len(path) <= 2 {
		return path
	}
	indexToRemove := []int{}
	step0 := path[0]
	step1 := path[1]
	for idx, step2 := range path[2:] {
		prevDir := determineDirection(genericCoord(step0), genericCoord(step1))
		dir := determineDirection(genericCoord(step1), genericCoord(step2))
		if prevDir == dir {
			indexToRemove = append(indexToRemove, idx+1) // +1 because we skip the initial step
		}
		step0 = step1
		step1 = step2
	}
	newPath := []gridCoord{}
	for idx, step := range path {
		if !slices.Contains(indexToRemove, idx) {
			newPath = append(newPath, step)
		}
	}
	log.Debugf("Reduced path from %v to %v", path, newPath)
	return newPath
}

func (g *graph) drawPath(e *edge) (*drawing, [][]drawingCoord, []direction) {
	path, stroke := e.path, e.stroke
	d := copyCanvas(g.drawing)
	previousCoord := path[0]
	linesDrawn := make([][]drawingCoord, 0)
	lineDirs := make([]direction, 0)
	var previousDrawingCoord drawingCoord
	for _, nextCoord := range path[1:] {
		previousDrawingCoord = g.edgeDrawingCoord(e, previousCoord)
		nextDrawingCoord := g.edgeDrawingCoord(e, nextCoord)
		if previousDrawingCoord.Equals(nextDrawingCoord) {
			log.Debugf("Skipping drawing identical line on %v", nextCoord)
			continue
		}
		dir := determineDirection(genericCoord(previousCoord), genericCoord(nextCoord))
		s := g.drawLine(d, previousDrawingCoord, nextDrawingCoord, 1, -1, stroke)
		if len(s) == 0 {
			// drawLine may return no coords if offsets collapse the line. Use at least one point so arrow and junction logic
			// can still infer a direction.
			s = append(s, previousDrawingCoord)
		}
		linesDrawn = append(linesDrawn, s)
		lineDirs = append(lineDirs, dir)
		previousCoord = nextCoord
	}
	return d, linesDrawn, lineDirs
}

// drawBoxStart marks where the edge leaves its source box with a junction
// glyph on the box border: the drawing coordinate of the path's first
// cell. Taking it from the first line drawn instead puts the glyph inside
// the box when that line is too short to be drawn, as a self-loop's first
// segment is with a small paddingY.
func (g *graph) drawBoxStart(e *edge, stroke edgeStroke) *drawing {
	d := *(copyCanvas(g.drawing))
	path := e.path
	from := g.edgeDrawingCoord(e, path[0])
	dir := determineDirection(genericCoord(path[0]), genericCoord(path[1]))
	log.Debugf("Drawing box start at %v with direction %v for line %v", from, dir, path)

	if g.useAscii {
		return &d
	}

	// A heavy line meeting a light box border looks mismatched through a
	// light T-junction glyph (e.g. "├"); leave the box's own light border
	// character in place instead.
	if stroke == strokeThick {
		return &d
	}

	switch dir {
	case Up:
		d[from.x][from.y] = "┴"
	case Down:
		d[from.x][from.y] = "┬"
	case Left:
		d[from.x][from.y] = "┤"
	case Right:
		d[from.x][from.y] = "├"
	}
	return &d
}

// drawBoxEnd is drawBoxStart's mirror for the destination end of a path.
func (g *graph) drawBoxEnd(lastLine []drawingCoord, dir direction, stroke edgeStroke) *drawing {
	d := *(copyCanvas(g.drawing))
	if len(lastLine) == 0 {
		return &d
	}
	to := lastLine[len(lastLine)-1]

	if g.useAscii || stroke == strokeThick {
		return &d
	}

	switch dir {
	case Up:
		d[to.x][to.y-1] = "┬"
	case Down:
		d[to.x][to.y+1] = "┴"
	case Left:
		d[to.x-1][to.y] = "├"
	case Right:
		d[to.x+1][to.y] = "┤"
	}
	return &d
}

func (g *graph) drawArrowHead(line []drawingCoord, fallback direction, head edgeHead) *drawing {
	d := *(copyCanvas(g.drawing))
	if len(line) == 0 {
		return &d
	}
	from := line[0]
	lastPos := line[len(line)-1]
	dir := determineDirection(genericCoord(from), genericCoord(lastPos))
	if len(line) == 1 || dir == Middle {
		dir = fallback
	}

	// Circle and cross heads are a single glyph regardless of travel direction.
	if head == headCircle || head == headCross {
		char := "o"
		if head == headCross {
			char = "x"
		}
		if !g.useAscii {
			char = "●"
			if head == headCross {
				char = "✕"
			}
		}
		d[lastPos.x][lastPos.y] = char
		return &d
	}

	var char string
	if !g.useAscii {
		switch dir {
		case Up:
			char = "▲"
		case Down:
			char = "▼"
		case Left:
			char = "◄"
		case Right:
			char = "►"
		case UpperRight:
			char = "◥"
		case UpperLeft:
			char = "◤"
		case LowerRight:
			char = "◢"
		case LowerLeft:
			char = "◣"
		default:
			switch fallback {
			case Up:
				char = "▲"
			case Down:
				char = "▼"
			case Left:
				char = "◄"
			case Right:
				char = "►"
			case UpperRight:
				char = "◥"
			case UpperLeft:
				char = "◤"
			case LowerRight:
				char = "◢"
			case LowerLeft:
				char = "◣"
			default:
				char = "●"
			}
		}
	} else {
		switch dir {
		case Up:
			char = "^"
		case Down:
			char = "v"
		case Left:
			char = "<"
		case Right:
			char = ">"
		default:
			switch fallback {
			case Up:
				char = "^"
			case Down:
				char = "v"
			case Left:
				char = "<"
			case Right:
				char = ">"
			default:
				char = "*"
			}
		}
	}

	d[lastPos.x][lastPos.y] = char
	return &d
}

func (g *graph) drawCorners(e *edge) *drawing {
	path, stroke := e.path, e.stroke
	d := copyCanvas(g.drawing)
	// Thick edges get the heavy box-drawing corner glyphs to match their
	// heavy line/arrowhead; ASCII has no distinct "thick corner" (still
	// "+"), and dotted corners are left as plain light corners.
	thick := !g.useAscii && stroke == strokeThick
	for idx, coord := range path {
		// Skip the first and last step
		if idx == 0 || idx == len(path)-1 {
			continue
		}
		drawingCoord := g.edgeDrawingCoord(e, coord)

		prevDir := determineDirection(genericCoord(path[idx-1]), genericCoord(coord))
		nextDir := determineDirection(genericCoord(coord), genericCoord(path[idx+1]))

		var corner string
		if !g.useAscii {
			switch {
			case (prevDir == Right && nextDir == Down) || (prevDir == Up && nextDir == Left):
				corner = "┐"
				if thick {
					corner = "┓"
				}
			case (prevDir == Right && nextDir == Up) || (prevDir == Down && nextDir == Left):
				corner = "┘"
				if thick {
					corner = "┛"
				}
			case (prevDir == Left && nextDir == Down) || (prevDir == Up && nextDir == Right):
				corner = "┌"
				if thick {
					corner = "┏"
				}
			case (prevDir == Left && nextDir == Up) || (prevDir == Down && nextDir == Right):
				corner = "└"
				if thick {
					corner = "┗"
				}
			default:
				corner = "+"
			}
		} else {
			corner = "+"
		}

		(*d)[drawingCoord.x][drawingCoord.y] = corner
	}
	return d
}

func (g *graph) drawArrowLabel(e *edge) *drawing {
	d := copyCanvas(g.drawing)
	lenLabel := len(e.text)
	if lenLabel == 0 {
		return d
	}

	if e.fanout {
		x, _, y := g.fanoutLabelBounds(e)
		d.drawText(drawingCoord{x: x, y: y}, e.text)
		return d
	}

	log.Debugf("Drawing text '%s' on gridline %v", e.text, e.labelLine)
	line := g.lineToDrawing(e.labelLine)
	if e.isBidirectional {
		line = insetLine(line, 2, 2) // reserve for label placement calc: <- (2 char) + {label} + -> (2 char)
	} else {
		line = insetLine(line, 1, 2) // reserve for label placement calc: - (1 char) + {label} + -> (2 char)
	}
	d.drawTextOnLine(line, e.text)
	return d
}

// insetLine returns a sub-segment with each endpoint moved inward along the line.
func insetLine(line []drawingCoord, insetStart, insetEnd int) []drawingCoord {
	if len(line) < 2 || (insetStart == 0 && insetEnd == 0) {
		return line
	}
	endInset := insetEnd
	if insetEnd > 0 {
		endInset = insetEnd - 1 // shift label right ~1 char so the start dash survives the centered placement
	}
	dir := determineDirection(genericCoord(line[0]), genericCoord(line[1]))
	a, b := line[0], line[1]
	switch dir {
	case Right:
		a.x += insetStart
		b.x -= endInset
	case Left:
		a.x -= insetStart
		b.x += endInset
	case Down:
		a.y += insetStart
		b.y -= endInset
	case Up:
		a.y -= insetStart
		b.y += endInset
	default:
		return line
	}
	return []drawingCoord{a, b}
}

func (d *drawing) drawTextOnLine(line []drawingCoord, label string) {
	// Write text in middle of the line
	//  123456789
	// |---------|
	//     123
	log.Debugf("Drawing text '%s' on drawingline %v", label, line)
	var minX, maxX, minY, maxY int
	if line[0].x > line[1].x {
		minX = line[1].x
		maxX = line[0].x
	} else {
		minX = line[0].x
		maxX = line[1].x
	}
	if line[0].y > line[1].y {
		minY = line[1].y
		maxY = line[0].y
	} else {
		minY = line[0].y
		maxY = line[1].y
	}
	middleX := minX + (maxX-minX)/2
	middleY := minY + (maxY-minY)/2
	startLabelCoord := drawingCoord{x: middleX - len(label)/2, y: middleY}
	d.drawText(startLabelCoord, label)
}
