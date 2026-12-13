package graph

import (
	"fmt"
	"strings"

	"github.com/gookit/color"
	"github.com/mattn/go-runewidth"
	log "github.com/sirupsen/logrus"
)

var junctionChars = []string{
	"─", // Horizontal line
	"│", // Vertical line
	"┌", // Top-left corner
	"┐", // Top-right corner
	"└", // Bottom-left corner
	"┘", // Bottom-right corner
	"├", // T-junction pointing right
	"┤", // T-junction pointing left
	"┬", // T-junction pointing down
	"┴", // T-junction pointing up
	"┼", // Cross junction
	"╴", // Left end of horizontal line
	"╵", // Top end of vertical line
	"╶", // Right end of horizontal line
	"╷", // Bottom end of vertical line
}

type drawing [][]string

type styleClass struct {
	name   string
	styles map[string]string
}

func (g *graph) drawNode(n *node) {
	log.Debug("Drawing node ", n.name, " at ", *n.drawingCoord)
	m := g.mergeDrawings(g.drawing, *n.drawingCoord, n.drawing)
	g.drawing = m
}

func (g *graph) drawEdge(e *edge) (*drawing, *drawing, *drawing, *drawing, *drawing) {
	from := e.from.gridCoord.Direction(e.startDir)
	to := e.to.gridCoord.Direction(e.endDir)
	log.Debugf("Drawing edge between %v (direction %v) and %v (direction %v)", *e.from, e.startDir, *e.to, e.endDir)
	return g.drawArrow(from, to, e)
}

type textCell struct {
	text  string
	width int
}

// textCells keeps combining marks and ZWJ sequences with the visible
// character they modify. Drawing each rune separately would shift later text.
func textCells(text string) []textCell {
	cells := make([]textCell, 0, len(text))
	var cluster strings.Builder
	clusterWidth := 0
	joinNext := false
	flush := func() {
		if cluster.Len() == 0 {
			return
		}
		value := cluster.String()
		cells = append(cells, textCell{text: value, width: runewidth.StringWidth(value)})
		cluster.Reset()
		clusterWidth = 0
	}

	for _, r := range text {
		runeWidth := runewidth.RuneWidth(r)
		if cluster.Len() > 0 && runeWidth > 0 && clusterWidth > 0 && !joinNext {
			flush()
		}
		cluster.WriteRune(r)
		if runeWidth > 0 && clusterWidth == 0 {
			clusterWidth = runeWidth
		}
		if r == '\u200d' {
			joinNext = true
		} else if runeWidth > 0 {
			joinNext = false
		}
	}
	flush()
	return cells
}

func drawTextCells(d *drawing, start drawingCoord, text string, style func(string) string) {
	textX := start.x
	lastCellX := start.x
	for _, cell := range textCells(text) {
		if cell.width == 0 {
			if lastCellX >= 0 && lastCellX < len(*d) && start.y >= 0 && start.y < len((*d)[lastCellX]) {
				(*d)[lastCellX][start.y] += style(cell.text)
			}
			continue
		}
		if textX < 0 || textX >= len(*d) || start.y < 0 || start.y >= len((*d)[textX]) {
			break
		}
		(*d)[textX][start.y] = style(cell.text)
		for offset := 1; offset < cell.width && textX+offset < len(*d); offset++ {
			(*d)[textX+offset][start.y] = ""
		}
		lastCellX = textX
		textX += cell.width
	}
}

// labelSpace stands for a blank inside an edge label while the label
// drawings are merged: mergeDrawings skips " " cells, so a plain blank
// would let the edge line under the label show through it ("-a-long-label->").
// graph.draw turns it back into a blank once the labels are merged.
const labelSpace = "\x00"

// drawLabelText draws an edge label, its blanks as labelSpace.
func (d *drawing) drawLabelText(start drawingCoord, text string) {
	d.increaseSize(start.x+runewidth.StringWidth(text), start.y)
	drawTextCells(d, start, text, func(value string) string {
		if value == " " {
			return labelSpace
		}
		return value
	})
}

// clearLabelSpaces turns the labelSpace cells back into blanks.
func (d *drawing) clearLabelSpaces() {
	for x := range *d {
		for y := range (*d)[x] {
			if (*d)[x][y] == labelSpace {
				(*d)[x][y] = " "
			}
		}
	}
}

func (d *drawing) drawText(start drawingCoord, text string) {
	// Increase dimensions if necessary. Use the visual width so multibyte
	// (e.g. Cyrillic, CJK) runes reserve the correct number of cells.
	textWidth := runewidth.StringWidth(text)
	d.increaseSize(start.x+textWidth, start.y)
	log.Debug("Drawing '", text, "' from ", start, " to ", drawingCoord{x: start.x + textWidth, y: start.y})
	drawTextCells(d, start, text, func(value string) string { return value })
}

func (g *graph) drawLine(d *drawing, from drawingCoord, to drawingCoord, offsetFrom int, offsetTo int, stroke edgeStroke) []drawingCoord {
	// Offset determines how far from the actual coord the line should start/stop.
	direction := determineDirection(genericCoord(from), genericCoord(to))
	drawnCoords := make([]drawingCoord, 0)
	log.Debug("Drawing line from ", from, " to ", to, " direction: ", direction, " offsetFrom: ", offsetFrom, " offsetTo: ", offsetTo, " stroke: ", stroke)
	if !g.useAscii {
		// Vertical glyph: solid "│", dotted "┆", thick "┃" - Unicode's own
		// dedicated dashed/heavy box-drawing glyphs, so (unlike ASCII) no
		// skip-cell pattern is needed for dotted; the glyph is dashed on its
		// own. Horizontal glyph: solid "─", dotted "┄", thick "━".
		vertical := "│"
		if stroke == strokeThick {
			vertical = "┃"
		} else if stroke == strokeDotted {
			vertical = "┆"
		}
		horizontal := "─"
		if stroke == strokeThick {
			horizontal = "━"
		} else if stroke == strokeDotted {
			horizontal = "┄"
		}
		switch direction {
		case Up:
			for y := from.y - offsetFrom; y >= to.y-offsetTo; y-- {
				drawnCoords = append(drawnCoords, drawingCoord{from.x, y})
				(*d)[from.x][y] = vertical
			}
		case Down:
			for y := from.y + offsetFrom; y <= to.y+offsetTo; y++ {
				drawnCoords = append(drawnCoords, drawingCoord{from.x, y})
				(*d)[from.x][y] = vertical
			}
		case Left:
			for x := from.x - offsetFrom; x >= to.x-offsetTo; x-- {
				drawnCoords = append(drawnCoords, drawingCoord{x, from.y})
				(*d)[x][from.y] = horizontal
			}
		case Right:
			for x := from.x + offsetFrom; x <= to.x+offsetTo; x++ {
				drawnCoords = append(drawnCoords, drawingCoord{x, from.y})
				(*d)[x][from.y] = horizontal
			}
		case UpperLeft:
			for x, y := from.x, from.y-offsetFrom; x >= to.x-offsetTo && y >= to.y-offsetTo; x, y = x-1, y-1 {
				drawnCoords = append(drawnCoords, drawingCoord{x, y})
				(*d)[x][y] = "╲"
			}
		case UpperRight:
			for x, y := from.x, from.y-offsetFrom; x <= to.x+offsetTo && y >= to.y-offsetTo; x, y = x+1, y-1 {
				drawnCoords = append(drawnCoords, drawingCoord{x, y})
				(*d)[x][y] = "╱"
			}
		case LowerLeft:
			for x, y := from.x, from.y+offsetFrom; x >= to.x-offsetTo && y <= to.y+offsetTo; x, y = x-1, y+1 {
				drawnCoords = append(drawnCoords, drawingCoord{x, y})
				(*d)[x][y] = "╱"
			}
		case LowerRight:
			for x, y := from.x, from.y+offsetFrom; x <= to.x+offsetTo && y <= to.y+offsetTo; x, y = x+1, y+1 {
				drawnCoords = append(drawnCoords, drawingCoord{x, y})
				(*d)[x][y] = "╲"
			}
		}
	} else {
		// Vertical glyphs: solid "|", dotted ":" (every row - ASCII has no
		// dashed-vertical glyph to space out), thick "I" (a plain, dot-less
		// stroke; ASCII has no true double-width vertical). Horizontal
		// glyph: solid/dotted share "-" (dotted skips every other cell
		// below), thick "=".
		vertical := "|"
		if stroke == strokeThick {
			vertical = "I"
		} else if stroke == strokeDotted {
			vertical = ":"
		}
		horizontal := "-"
		if stroke == strokeThick {
			horizontal = "="
		}
		switch direction {
		case Up:
			for y := from.y - offsetFrom; y >= to.y-offsetTo; y-- {
				drawnCoords = append(drawnCoords, drawingCoord{from.x, y})
				(*d)[from.x][y] = vertical
			}
		case Down:
			for y := from.y + offsetFrom; y <= to.y+offsetTo; y++ {
				drawnCoords = append(drawnCoords, drawingCoord{from.x, y})
				(*d)[from.x][y] = vertical
			}
		case Left:
			for i, x := 0, from.x-offsetFrom; x >= to.x-offsetTo; i, x = i+1, x-1 {
				drawnCoords = append(drawnCoords, drawingCoord{x, from.y})
				if stroke != strokeDotted || i%2 == 0 {
					(*d)[x][from.y] = horizontal
				}
			}
		case Right:
			for i, x := 0, from.x+offsetFrom; x <= to.x+offsetTo; i, x = i+1, x+1 {
				drawnCoords = append(drawnCoords, drawingCoord{x, from.y})
				if stroke != strokeDotted || i%2 == 0 {
					(*d)[x][from.y] = horizontal
				}
			}
		case UpperLeft:
			for x, y := from.x, from.y-offsetFrom; x >= to.x-offsetTo && y >= to.y-offsetTo; x, y = x-1, y-1 {
				drawnCoords = append(drawnCoords, drawingCoord{x, y})
				(*d)[x][y] = "\\"
			}
		case UpperRight:
			for x, y := from.x, from.y-offsetFrom; x <= to.x+offsetTo && y >= to.y-offsetTo; x, y = x+1, y-1 {
				drawnCoords = append(drawnCoords, drawingCoord{x, y})
				(*d)[x][y] = "/"
			}
		case LowerLeft:
			for x, y := from.x, from.y+offsetFrom; x >= to.x-offsetTo && y <= to.y+offsetTo; x, y = x-1, y+1 {
				drawnCoords = append(drawnCoords, drawingCoord{x, y})
				(*d)[x][y] = "/"
			}
		case LowerRight:
			for x, y := from.x, from.y+offsetFrom; x <= to.x+offsetTo && y <= to.y+offsetTo; x, y = x+1, y+1 {
				drawnCoords = append(drawnCoords, drawingCoord{x, y})
				(*d)[x][y] = "\\"
			}
		}
	}
	return drawnCoords
}

// Draw lays out and renders a parsed graph as text.
func Draw(properties *Properties) string {
	g := mkGraph(properties.data, properties.nodeSpecs)
	g.setStyleClasses(properties)
	g.paddingX = properties.paddingX
	g.paddingY = properties.paddingY
	g.useAscii = properties.useAscii
	g.setSubgraphs(properties.subgraphs)
	g.createMapping()
	d := g.draw()
	if properties.ShowCoords {
		d = d.debugDrawingWrapper()
		d = d.debugCoordWrapper(g)
	}
	s := drawingToString(d)
	return s
}

func drawBox(n *node, g graph) *drawing {
	// Box is always 3x3 on the grid
	w := 0
	for i := 0; i < 2; i++ {
		w += g.columnWidth[n.gridCoord.x+i]
	}
	h := 0
	for i := 0; i < 2; i++ {
		h += g.rowHeight[n.gridCoord.y+i]
	}

	from := drawingCoord{0, 0}
	to := drawingCoord{w, h}
	boxDrawing := *(mkDrawing(Max(from.x, to.x), Max(from.y, to.y)))
	log.Debug("Drawing box from ", from, " to ", to)
	if !g.useAscii {
		// Draw top border
		for x := from.x + 1; x < to.x; x++ {
			boxDrawing[x][from.y] = "─" // Horizontal line
		}
		// Draw bottom border
		for x := from.x + 1; x < to.x; x++ {
			boxDrawing[x][to.y] = "─" // Horizontal line
		}
		// Draw left border
		for y := from.y + 1; y < to.y; y++ {
			boxDrawing[from.x][y] = "│" // Vertical line
		}
		// Draw right border
		for y := from.y + 1; y < to.y; y++ {
			boxDrawing[to.x][y] = "│" // Vertical line
		}
		// Draw corners
		boxDrawing[from.x][from.y] = "┌" // Top left corner
		boxDrawing[to.x][from.y] = "┐"   // Top right corner
		boxDrawing[from.x][to.y] = "└"   // Bottom left corner
		boxDrawing[to.x][to.y] = "┘"     // Bottom right corner
	} else {
		// Draw top border
		for x := from.x + 1; x < to.x; x++ {
			boxDrawing[x][from.y] = "-" // Horizontal line
		}
		// Draw bottom border
		for x := from.x + 1; x < to.x; x++ {
			boxDrawing[x][to.y] = "-" // Horizontal line
		}
		// Draw left border
		for y := from.y + 1; y < to.y; y++ {
			boxDrawing[from.x][y] = "|" // Vertical line
		}
		// Draw right border
		for y := from.y + 1; y < to.y; y++ {
			boxDrawing[to.x][y] = "|" // Vertical line
		}
		// Draw corners
		boxDrawing[from.x][from.y] = "+" // Top left corner
		boxDrawing[to.x][from.y] = "+"   // Top right corner
		boxDrawing[from.x][to.y] = "+"   // Bottom left corner
		boxDrawing[to.x][to.y] = "+"     // Bottom right corner
	}
	// Draw label lines inside the padded content area.
	innerTop := from.y + 1
	innerHeight := h - 1
	contentTop := innerTop + (innerHeight-n.label.contentHeight())/2
	for lineIdx, line := range n.label.lines {
		textY := contentTop + lineIdx*(graphLabelLineGap+1)
		textWidth := runewidth.StringWidth(line)
		textX := from.x + w/2 - CeilDiv(textWidth, 2) + 1
		if textWidth == 0 {
			textX = from.x + 1
		}
		drawTextCells(&boxDrawing, drawingCoord{x: textX, y: textY}, line, func(value string) string {
			return wrapTextInColor(value, n.styleClass.styles["color"], g.styleType)
		})
	}

	return &boxDrawing
}

func drawSubgraph(sg *subgraph, g graph) *drawing {
	// Calculate dimensions
	width := sg.maxX - sg.minX
	height := sg.maxY - sg.minY

	if width <= 0 || height <= 0 {
		return mkDrawing(0, 0)
	}

	from := drawingCoord{0, 0}
	to := drawingCoord{width, height}
	subgraphDrawing := *(mkDrawing(width, height))

	log.Debugf("Drawing subgraph %s from (%d,%d) to (%d,%d)", sg.name, from.x, from.y, to.x, to.y)

	if !g.useAscii {
		// Draw top border
		for x := from.x + 1; x < to.x; x++ {
			subgraphDrawing[x][from.y] = "─"
		}
		// Draw bottom border
		for x := from.x + 1; x < to.x; x++ {
			subgraphDrawing[x][to.y] = "─"
		}
		// Draw left border
		for y := from.y + 1; y < to.y; y++ {
			subgraphDrawing[from.x][y] = "│"
		}
		// Draw right border
		for y := from.y + 1; y < to.y; y++ {
			subgraphDrawing[to.x][y] = "│"
		}
		// Draw corners
		subgraphDrawing[from.x][from.y] = "┌"
		subgraphDrawing[to.x][from.y] = "┐"
		subgraphDrawing[from.x][to.y] = "└"
		subgraphDrawing[to.x][to.y] = "┘"
	} else {
		// Draw top border
		for x := from.x + 1; x < to.x; x++ {
			subgraphDrawing[x][from.y] = "-"
		}
		// Draw bottom border
		for x := from.x + 1; x < to.x; x++ {
			subgraphDrawing[x][to.y] = "-"
		}
		// Draw left border
		for y := from.y + 1; y < to.y; y++ {
			subgraphDrawing[from.x][y] = "|"
		}
		// Draw right border
		for y := from.y + 1; y < to.y; y++ {
			subgraphDrawing[to.x][y] = "|"
		}
		// Draw corners
		subgraphDrawing[from.x][from.y] = "+"
		subgraphDrawing[to.x][from.y] = "+"
		subgraphDrawing[from.x][to.y] = "+"
		subgraphDrawing[to.x][to.y] = "+"
	}

	// NOTE: Label is now drawn separately in drawSubgraphLabel to prevent arrows from overwriting it

	return &subgraphDrawing
}

func drawSubgraphLabel(sg *subgraph, g graph) (*drawing, drawingCoord) {
	// Calculate dimensions
	width := sg.maxX - sg.minX
	height := sg.maxY - sg.minY

	if width <= 0 || height <= 0 {
		return mkDrawing(0, 0), drawingCoord{0, 0}
	}

	from := drawingCoord{0, 0}
	to := drawingCoord{width, height}
	labelDrawing := *(mkDrawing(width, height))

	// Draw label centered at top.
	for lineIdx, line := range sg.label.lines {
		labelY := from.y + 1 + lineIdx*(graphLabelLineGap+1)
		labelX := from.x + width/2 - runewidth.StringWidth(line)/2
		if labelX < from.x+1 {
			labelX = from.x + 1
		}
		if runewidth.StringWidth(line) == 0 && labelX >= to.x {
			labelX = to.x - 1
		}
		drawTextCells(&labelDrawing, drawingCoord{x: labelX, y: labelY}, line, func(value string) string {
			return value
		})
	}

	// Return label drawing and its offset position
	offset := drawingCoord{sg.minX, sg.minY}
	return &labelDrawing, offset
}

func wrapTextInColor(text, c, styleType string) string {
	if c == "" {
		return text
	}
	if styleType == "html" {
		return fmt.Sprintf("<span style='color: %s'>%s</span>", c, text)
	} else if styleType == "cli" {
		cliColor := color.HEX(c)
		return cliColor.Sprint(text)
	} else {
		log.Warnf("Unknown style type %s", styleType)
		return text
	}
}

func (d *drawing) increaseSize(x int, y int) {
	currSizeX, currSizeY := getDrawingSize(d)
	drawingWithNewSize := mkDrawing(Max(x, currSizeX), Max(y, currSizeY))
	// For increaseSize, we don't need junction merging, so just copy the drawing
	for x := 0; x < len(*drawingWithNewSize); x++ {
		for y := 0; y < len((*drawingWithNewSize)[0]); y++ {
			if x < len(*d) && y < len((*d)[0]) {
				(*drawingWithNewSize)[x][y] = (*d)[x][y]
			}
		}
	}
	*d = *drawingWithNewSize
}

func (g *graph) setDrawingSizeToGridConstraints() {
	// Get largest column and row size
	maxX := 0
	maxY := 0
	for _, w := range g.columnWidth {
		maxX += w
	}
	for _, h := range g.rowHeight {
		maxY += h
	}
	// Increase size of drawing to fit all nodes
	g.drawing.increaseSize(maxX-1, maxY-1)
}

func mergeJunctions(c1, c2 string) string {
	// Define all possible junction combinations
	junctionMap := map[string]map[string]string{
		"─": {"│": "┼", "┌": "┬", "┐": "┬", "└": "┴", "┘": "┴", "├": "┼", "┤": "┼", "┬": "┬", "┴": "┴"},
		"│": {"─": "┼", "┌": "├", "┐": "┤", "└": "├", "┘": "┤", "├": "├", "┤": "┤", "┬": "┼", "┴": "┼"},
		"┌": {"─": "┬", "│": "├", "┐": "┬", "└": "├", "┘": "┼", "├": "├", "┤": "┼", "┬": "┬", "┴": "┼"},
		"┐": {"─": "┬", "│": "┤", "┌": "┬", "└": "┼", "┘": "┤", "├": "┼", "┤": "┤", "┬": "┬", "┴": "┼"},
		"└": {"─": "┴", "│": "├", "┌": "├", "┐": "┼", "┘": "┴", "├": "├", "┤": "┼", "┬": "┼", "┴": "┴"},
		"┘": {"─": "┴", "│": "┤", "┌": "┼", "┐": "┤", "└": "┴", "├": "┼", "┤": "┤", "┬": "┼", "┴": "┴"},
		"├": {"─": "┼", "│": "├", "┌": "├", "┐": "┼", "└": "├", "┘": "┼", "┤": "┼", "┬": "┼", "┴": "┼"},
		"┤": {"─": "┼", "│": "┤", "┌": "┼", "┐": "┤", "└": "┼", "┘": "┤", "├": "┼", "┬": "┼", "┴": "┼"},
		"┬": {"─": "┬", "│": "┼", "┌": "┬", "┐": "┬", "└": "┼", "┘": "┼", "├": "┼", "┤": "┼", "┴": "┼"},
		"┴": {"─": "┴", "│": "┼", "┌": "┼", "┐": "┼", "└": "┴", "┘": "┴", "├": "┼", "┤": "┼", "┬": "┼"},
	}

	// Check if there's a defined merge for the two characters
	if merged, ok := junctionMap[c1][c2]; ok {
		log.Debugf("Merging %s and %s to %s", c1, c2, merged)
		return merged
	}

	// If no merge is defined, return c1 as a fallback
	return c1
}

func (g *graph) mergeDrawings(baseDrawing *drawing, mergeCoord drawingCoord, drawings ...*drawing) *drawing {
	// Find the maximum dimensions
	maxX, maxY := getDrawingSize(baseDrawing)
	for _, d := range drawings {
		dX, dY := getDrawingSize(d)
		maxX = Max(maxX, dX+mergeCoord.x)
		maxY = Max(maxY, dY+mergeCoord.y)
	}

	// Create a new merged drawing with the maximum dimensions
	mergedDrawing := mkDrawing(maxX, maxY)

	// Copy the base drawing
	for x := 0; x <= maxX; x++ {
		for y := 0; y <= maxY; y++ {
			if x < len(*baseDrawing) && y < len((*baseDrawing)[0]) {
				(*mergedDrawing)[x][y] = (*baseDrawing)[x][y]
			}
		}
	}

	// Merge all other drawings
	for _, d := range drawings {
		for x := 0; x < len(*d); x++ {
			for y := 0; y < len((*d)[0]); y++ {
				c := (*d)[x][y]
				if c != " " {
					currentChar := (*mergedDrawing)[x+mergeCoord.x][y+mergeCoord.y]
					if !g.useAscii && isJunctionChar(c) && isJunctionChar(currentChar) {
						(*mergedDrawing)[x+mergeCoord.x][y+mergeCoord.y] = mergeJunctions(currentChar, c)
					} else {
						(*mergedDrawing)[x+mergeCoord.x][y+mergeCoord.y] = c
					}
				}
			}
		}
	}

	return mergedDrawing
}

func isJunctionChar(c string) bool {
	for _, junctionChar := range junctionChars {
		if c == junctionChar {
			return true
		}
	}
	return false
}

func drawingToString(d *drawing) string {
	maxX, maxY := getDrawingSize(d)
	dBuilder := strings.Builder{}
	for y := 0; y <= maxY; y++ {
		for x := 0; x <= maxX; x++ {
			dBuilder.WriteString((*d)[x][y])
		}
		if y != maxY {
			dBuilder.WriteString("\n")
		}
	}
	return dBuilder.String()
}

func mkDrawing(x int, y int) *drawing {
	d := make(drawing, x+1)
	for i := 0; i <= x; i++ {
		d[i] = make([]string, y+1)
		for j := 0; j <= y; j++ {
			d[i][j] = " "
		}
	}
	return &d
}

func copyCanvas(toBeCopied *drawing) *drawing {
	x, y := getDrawingSize(toBeCopied)
	return mkDrawing(x, y)
}

func getDrawingSize(d *drawing) (int, int) {
	return len(*d) - 1, len((*d)[0]) - 1
}

func determineDirection(from genericCoord, to genericCoord) direction {
	if from.x == to.x {
		if from.y < to.y {
			return Down
		} else {
			return Up
		}
	} else if from.y == to.y {
		if from.x < to.x {
			return Right
		} else {
			return Left
		}
	} else if from.x < to.x {
		if from.y < to.y {
			return LowerRight
		} else {
			return UpperRight
		}
	} else {
		if from.y < to.y {
			return LowerLeft
		} else {
			return UpperLeft
		}
	}
}

func (d drawing) debugDrawingWrapper() *drawing {
	maxX, maxY := getDrawingSize(&d)
	debugDrawing := *mkDrawing(maxX+2, maxY+1)
	for x := 0; x <= maxX; x++ {
		debugDrawing[x+2][0] = fmt.Sprintf("%d", x%10)
	}
	for y := 0; y <= maxY; y++ {
		debugDrawing[0][y+1] = fmt.Sprintf("%2d", y)
	}

	// For debug wrapper, we don't need junction merging, so just copy
	for x := 0; x < len(debugDrawing); x++ {
		for y := 0; y < len(debugDrawing[0]); y++ {
			if x >= 2 && y >= 1 && x-2 < len(d) && y-1 < len(d[0]) {
				debugDrawing[x][y] = d[x-2][y-1]
			}
		}
	}
	return &debugDrawing
}

func (d drawing) debugCoordWrapper(g graph) *drawing {
	maxX, maxY := getDrawingSize(&d)
	debugDrawing := *mkDrawing(maxX+2, maxY+1)
	currX := 3
	currY := 2
	for x := 0; currX <= maxX+g.columnWidth[x]; x++ {
		w := g.columnWidth[x]
		// debugPos := currX + w/2
		debugPos := currX
		// log.Debugf("Grid coord %d has width %d: %d", x, w, currX)
		debugDrawing[debugPos][0] = fmt.Sprintf("%d", x%10)
		currX += w
	}
	for y := 0; currY <= maxY+g.rowHeight[y]; y++ {
		h := g.rowHeight[y]
		debugPos := currY + h/2
		debugDrawing[0][debugPos] = fmt.Sprintf("%d", y%10)
		currY += h
	}

	return g.mergeDrawings(&debugDrawing, drawingCoord{1, 1}, &d)
}
