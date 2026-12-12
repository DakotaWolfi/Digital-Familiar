package familiar

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"io"
	"slices"
	"strings"
)

type DrawingPlan struct {
	Title, Subject, Description string
	Palette                     []string
	Ops                         []DrawingOp
}

type DrawingOp struct {
	Kind, Shape string
	Colour      int
	To          int
	Points      []int
}

func validCanvas(w, h int) bool {
	return w == h && slices.Contains([]int{64, 128, 256, 512, 1024}, w) || w == 16 && h == 16 || w == 32 && h == 32 || w == 48 && h == 32 || w == 64 && h == 48
}

// Accept either a flat coordinate list or a list of [x,y] pairs.
func (op *DrawingOp) UnmarshalJSON(raw []byte) error {
	type drawingOp DrawingOp
	var input struct {
		drawingOp
		Points json.RawMessage
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		return err
	}
	*op = DrawingOp(input.drawingOp)
	if len(input.Points) != 0 {
		var flat []*int
		if err := json.Unmarshal(input.Points, &flat); err == nil {
			for _, coordinate := range flat {
				if coordinate == nil {
					return errors.New("points must be integer coordinates")
				}
				op.Points = append(op.Points, *coordinate)
			}
		} else {
			var pairs [][]*int
			if err := json.Unmarshal(input.Points, &pairs); err != nil {
				return errors.New("points must be integer coordinates or [x,y] pairs")
			}
			for _, pair := range pairs {
				if len(pair) != 2 || pair[0] == nil || pair[1] == nil {
					return errors.New("each point must contain exactly two integers")
				}
				op.Points = append(op.Points, *pair[0], *pair[1])
			}
		}
	}
	if op.Kind == "fill" {
		switch op.Shape {
		case "rectangle", "circle", "ellipse", "polygon":
			op.Kind, op.Shape = op.Shape, ""
		case "diamond", "leaf":
			op.Kind = "shape"
		case "":
		default:
			return errors.New("unknown fill shape")
		}
	}
	return nil
}

var errTruncatedDrawing = errors.New("truncated drawing JSON")

func parseDrawingPlan(text string) (DrawingPlan, error) {
	var plan DrawingPlan
	if len(text) > maxDrawingResponse {
		return plan, errors.New("drawing plan exceeds size limit")
	}
	text = strings.TrimSpace(text)
	if strings.HasPrefix(text, "<think>") {
		_, remaining, complete := strings.Cut(text, "</think>")
		if !complete {
			return plan, fmt.Errorf("%w: unfinished reasoning block", errTruncatedDrawing)
		}
		text = strings.TrimSpace(remaining)
	}
	if strings.HasPrefix(text, "```") {
		header, body, complete := strings.Cut(text, "\n")
		if complete && (strings.TrimSpace(header) == "```json" || strings.TrimSpace(header) == "```") {
			text = strings.TrimSpace(strings.TrimSuffix(body, "```"))
		}
	}
	if text == "" {
		return plan, errors.New("provider returned no drawing JSON")
	}
	decoder := json.NewDecoder(strings.NewReader(text))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&plan); err != nil {
		if errors.Is(err, io.ErrUnexpectedEOF) {
			return plan, fmt.Errorf("%w: incomplete JSON object", errTruncatedDrawing)
		}
		return plan, err
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		return plan, errors.New("unexpected text after drawing plan")
	}
	return plan, nil
}

func drawPainting(plan DrawingPlan, width, height int) ([]byte, error) {
	if !validCanvas(width, height) || plan.Title == "" || plan.Subject == "" || plan.Description == "" ||
		bounded(plan.Title, 56) != plan.Title || bounded(plan.Subject, 60) != plan.Subject || bounded(plan.Description, 160) != plan.Description ||
		len(plan.Palette) < 1 || len(plan.Palette) > 12 || len(plan.Ops) < 1 || len(plan.Ops) > maxDrawingOperations {
		return nil, errors.New("invalid drawing plan")
	}
	palette := make([][3]byte, len(plan.Palette))
	for i, rgb := range plan.Palette {
		var e error
		if len(rgb) != 6 {
			return nil, errors.New("invalid palette colour")
		}
		if _, e = hex.Decode(palette[i][:], []byte(rgb)); e != nil {
			return nil, e
		}
	}
	pixels := make([]byte, 3*width*height)
	canvas := image.Rect(0, 0, width, height)
	for _, op := range plan.Ops {
		if op.Colour < 0 || op.Colour >= len(palette) || op.To < 0 || op.To >= len(palette) ||
			len(op.Points)%2 != 0 || len(op.Points) > 24 {
			return nil, errors.New("invalid drawing operation")
		}
		points := make([]image.Point, len(op.Points)/2)
		for i := range points {
			points[i] = image.Pt(op.Points[2*i], op.Points[2*i+1])
			if !points[i].In(canvas) {
				return nil, errors.New("drawing operation leaves the canvas")
			}
		}
		colour := palette[op.Colour]
		plot := func(x, y int, rgb [3]byte) {
			i := 3 * (y*width + x)
			copy(pixels[i:i+3], rgb[:])
		}
		switch op.Kind {
		case "fill", "gradient":
			if len(points) != 0 {
				return nil, errors.New("fill and gradient take no points")
			}
			for y := range height {
				rgb := colour
				if op.Kind == "gradient" {
					for channel, channelValue := range colour {
						rgb[channel] = byte((int(channelValue)*(height-1-y) + int(palette[op.To][channel])*y) / (height - 1))
					}
				}
				copy(pixels[y*width*3:(y+1)*width*3], bytes.Repeat(rgb[:], width))
			}
		case "pixel":
			if len(points) != 1 {
				return nil, errors.New("pixel takes one point")
			}
			plot(points[0].X, points[0].Y, colour)
		case "line":
			if len(points) != 2 {
				return nil, errors.New("line takes two points")
			}
			rasterLine(points[0], points[1], func(x, y int) { plot(x, y, colour) })
		case "rectangle", "circle", "ellipse", "shape":
			if len(points) != 2 {
				return nil, errors.New("area takes two opposite corners")
			}
			a, b := points[0], points[1]
			left, right, top, bottom := min(a.X, b.X), max(a.X, b.X), min(a.Y, b.Y), max(a.Y, b.Y)
			w, h := right-left, bottom-top
			if op.Kind == "circle" && w != h || op.Kind == "shape" && !contains([]string{"diamond", "leaf"}, op.Shape) {
				return nil, errors.New("invalid circle or reusable shape")
			}
			for y := top; y <= bottom; y++ {
				for x := left; x <= right; x++ {
					dx, dy := absInt(2*x-left-right), absInt(2*y-top-bottom)
					inside := op.Kind == "rectangle" || w == 0 || h == 0
					switch {
					case op.Kind == "ellipse" || op.Kind == "circle":
						inside = inside || int64(dx)*int64(dx)*int64(h)*int64(h)+int64(dy)*int64(dy)*int64(w)*int64(w) <= int64(w)*int64(w)*int64(h)*int64(h)
					case op.Shape == "diamond":
						inside = inside || dx*h+dy*w <= w*h
					case op.Shape == "leaf":
						inside = inside || dx*h+dy*w+dx*dy <= w*h
					}
					if inside {
						plot(x, y, colour)
					}
				}
			}
		case "polygon":
			if len(points) < 3 {
				return nil, errors.New("polygon takes three to twelve vertices")
			}
			for y := range height {
				for x := range width {
					if inPolygon(points, x, y) {
						plot(x, y, colour)
					}
				}
			}
			for i, p := range points {
				rasterLine(p, points[(i+1)%len(points)], func(x, y int) { plot(x, y, colour) })
			}
		default:
			return nil, errors.New("unknown drawing operation")
		}
	}
	return pixels, nil
}

func rasterLine(a, b image.Point, plot func(int, int)) {
	dx, dy := absInt(b.X-a.X), -absInt(b.Y-a.Y)
	sx, sy, err := 1, 1, dx+dy
	if a.X > b.X {
		sx = -1
	}
	if a.Y > b.Y {
		sy = -1
	}
	for {
		plot(a.X, a.Y)
		if a == b {
			return
		}
		e := 2 * err
		if e >= dy {
			err, a.X = err+dy, a.X+sx
		}
		if e <= dx {
			err, a.Y = err+dx, a.Y+sy
		}
	}
}

func inPolygon(points []image.Point, x, y int) bool {
	inside := false
	a := points[len(points)-1]
	for _, b := range points {
		if a.Y > y != (b.Y > y) {
			left := (b.X - a.X) * (y - a.Y)
			right := (x - a.X) * (b.Y - a.Y)
			if b.Y > a.Y && left > right || b.Y < a.Y && left < right {
				inside = !inside
			}
		}
		a = b
	}
	return inside
}
