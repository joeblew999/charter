package letter

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// lowered is an element's style in the CSS a mail program reads: each declaration with its colours, its sums and
// its lengths made plain, its sides named by where they are, and those a message has no use for (or cannot say)
// left out.
func lowered(style string, rtl bool) string {
	var out []string
	for _, declaration := range declarations(style) {
		name, value, ok := strings.Cut(declaration, ":")
		name, value = strings.ToLower(strings.TrimSpace(name)), strings.TrimSpace(value)
		if !ok || name == "" || value == "" || unsaid(name) {
			continue
		}
		value = sums(lengths(colours(value)))
		// What still asks a browser to work something out says nothing to a mail program.
		if strings.Contains(value, "var(") || strings.Contains(value, "calc(") || strings.Contains(value, "color-mix(") || strings.Contains(value, "oklch(") {
			continue
		}
		// A length of the window it is read in is a browser's to work out.
		if viewport.MatchString(value) {
			continue
		}
		for _, side := range sides(name, rtl) {
			out = append(out, side+": "+value)
		}
	}
	return strings.Join(drawnByAll(out), "; ")
}

var viewport = regexp.MustCompile(`\d(?:svh|dvh|lvh|vh|svw|dvw|lvw|vw)\b`)

// drawnByAll says how an element is laid out in the way every mail program draws, and in no other. Rows, columns
// and the space between them (flex, grid, gap) are followed by some mail programs and not by others, and a message
// that reads well in one and is a heap in the next is worse than one that is plain in all: so a row or a column is
// a block, and what sits in a line with a height of its own (a button, a badge) is a block in the line, with its
// words set in the middle of its height by the height of their line. A page that is to be a message spaces its
// parts with their own margins (the layout screen's letter parts do), and what it looks like here is then what
// it looks like in a mailbox.
func drawnByAll(declarations []string) []string {
	height, button := "", false
	for _, d := range declarations {
		switch name, value, _ := strings.Cut(d, ": "); {
		case name == "display" && value == "inline-flex":
			button = true
		case name == "height":
			height = value
		}
	}
	out := declarations[:0:0]
	for _, d := range declarations {
		name, value, _ := strings.Cut(d, ": ")
		switch {
		case rowsAndColumns(name):
		case name == "display" && (value == "flex" || value == "grid"):
			out = append(out, "display: block")
		case name == "display" && (value == "inline-flex" || value == "inline-grid"):
			out = append(out, "display: inline-block")
		case button && name == "line-height" && height != "":
		default:
			out = append(out, d)
		}
	}
	if button && height != "" {
		out = append(out, "line-height: "+height)
	}
	return out
}

// rowsAndColumns reports whether a property is of how a row, a column or a grid lays out what is in it.
func rowsAndColumns(name string) bool {
	for _, prefix := range []string{"gap", "row-gap", "column-gap", "flex", "align-items", "align-self", "align-content", "justify", "place", "grid", "order"} {
		if name == prefix || strings.HasPrefix(name, prefix+"-") {
			return true
		}
	}
	return false
}

// declarations splits a style at its semicolons, but not at one inside brackets or a quoted string.
func declarations(style string) []string {
	var out []string
	depth, quote, start := 0, byte(0), 0
	for i := 0; i < len(style); i++ {
		switch c := style[i]; {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '(':
			depth++
		case c == ')':
			depth--
		case c == ';' && depth == 0:
			out = append(out, style[start:i])
			start = i + 1
		}
	}
	return append(out, style[start:])
}

// unsaid reports whether a property is left out of a message: a custom property, what moves or answers a pointer,
// and what mail programs drop or draw wrongly.
func unsaid(name string) bool {
	if strings.HasPrefix(name, "--") || strings.HasPrefix(name, "-webkit-") || strings.HasPrefix(name, "-moz-") {
		return true
	}
	for _, prefix := range []string{"transition", "animation", "outline", "cursor", "pointer-events", "user-select", "will-change",
		"box-shadow", "backdrop-filter", "filter", "scroll-", "overscroll", "touch-action", "appearance", "tab-size", "font-feature-settings",
		"font-variation-settings", "text-size-adjust", "accent-color", "caret-color", "contain", "isolation", "z-index", "position",
		"inset", "top", "right", "bottom", "left", "transform", "translate", "rotate", "scale", "overflow", "text-overflow", "resize", "object-"} {
		if name == prefix || strings.HasPrefix(name, prefix+"-") || (strings.HasSuffix(prefix, "-") && strings.HasPrefix(name, prefix)) {
			return true
		}
	}
	return false
}

// sides names a property by where its side is: what CSS names by the direction of writing (padding-inline, the
// start of a margin) is not read by every mail program.
func sides(name string, rtl bool) []string {
	start, end := "left", "right"
	if rtl {
		start, end = end, start
	}
	for _, box := range []string{"padding", "margin"} {
		switch name {
		case box + "-inline":
			return []string{box + "-left", box + "-right"}
		case box + "-block":
			return []string{box + "-top", box + "-bottom"}
		case box + "-inline-start":
			return []string{box + "-" + start}
		case box + "-inline-end":
			return []string{box + "-" + end}
		case box + "-block-start":
			return []string{box + "-top"}
		case box + "-block-end":
			return []string{box + "-bottom"}
		}
	}
	switch name {
	case "border-inline-start-width":
		return []string{"border-" + start + "-width"}
	case "border-inline-end-width":
		return []string{"border-" + end + "-width"}
	case "border-block-start-width":
		return []string{"border-top-width"}
	case "border-block-end-width":
		return []string{"border-bottom-width"}
	case "inline-size":
		return []string{"width"}
	case "block-size":
		return []string{"height"}
	case "max-inline-size":
		return []string{"max-width"}
	case "min-block-size":
		return []string{"min-height"}
	}
	return []string{name}
}

// colours writes each oklch() colour as red, green and blue, which is every mail program's own: gsxui's themes are
// oklch throughout.
func colours(value string) string {
	return oklch.ReplaceAllStringFunc(value, func(colour string) string {
		m := oklch.FindStringSubmatch(colour)
		l, c, h := number(m[1]), number(m[2]), number(m[3])
		if strings.HasSuffix(m[1], "%") {
			l /= 100
		}
		a, b := c*math.Cos(h*math.Pi/180), c*math.Sin(h*math.Pi/180)
		// Oklab to linear sRGB (Björn Ottosson's matrices), then to sRGB as it is written.
		long, medium, short := cube(l+0.3963377774*a+0.2158037573*b), cube(l-0.1055613458*a-0.0638541728*b), cube(l-0.0894841775*a-1.2914855480*b)
		red := written(4.0767416621*long - 3.3077115913*medium + 0.2309699292*short)
		green := written(-1.2684380046*long + 2.6097574011*medium - 0.3413193965*short)
		blue := written(-0.0041960863*long - 0.7034186147*medium + 1.7076147010*short)
		if m[4] == "" {
			return fmt.Sprintf("rgb(%d, %d, %d)", red, green, blue)
		}
		alpha := number(m[4])
		if strings.HasSuffix(m[4], "%") {
			alpha /= 100
		}
		return fmt.Sprintf("rgba(%d, %d, %d, %s)", red, green, blue, strconv.FormatFloat(alpha, 'f', -1, 64))
	})
}

var oklch = regexp.MustCompile(`oklch\(\s*([\d.]+%?)\s+([\d.]+)\s+([\d.]+)(?:deg)?\s*(?:/\s*([\d.]+%?)\s*)?\)`)

func number(s string) float64 {
	f, _ := strconv.ParseFloat(strings.TrimSuffix(s, "%"), 64)
	return f
}

func cube(x float64) float64 { return x * x * x }

// written is a linear channel as sRGB writes it, 0 to 255.
func written(x float64) int {
	if x <= 0.0031308 {
		x *= 12.92
	} else {
		x = 1.055*math.Pow(x, 1/2.4) - 0.055
	}
	return int(math.Round(255 * math.Max(0, math.Min(1, x))))
}

// lengths writes a rem as pixels: a rem is 16 px wherever nothing says otherwise, and not every mail program
// knows the unit.
func lengths(value string) string {
	return rem.ReplaceAllStringFunc(value, func(length string) string {
		return trimmed(number(strings.TrimSuffix(length, "rem"))*16) + "px"
	})
}

var rem = regexp.MustCompile(`(?:\d+\.?\d*|\.\d+)rem\b`)

func trimmed(f float64) string {
	return strconv.FormatFloat(math.Round(f*1000)/1000, 'f', -1, 64)
}

// sums does the arithmetic of a calc() whose terms are plain numbers and pixels, innermost first: Tailwind writes
// a space as calc(.25rem * 4). One it cannot do (a percentage with a length) is left as written.
func sums(value string) string {
	for range 8 {
		done := calc.ReplaceAllStringFunc(value, func(sum string) string {
			if result, ok := sumOf(calc.FindStringSubmatch(sum)[1]); ok {
				return result
			}
			return sum
		})
		if done == value {
			break
		}
		value = done
	}
	return value
}

// The innermost calc(): one with no bracket in it.
var calc = regexp.MustCompile(`calc\(([^()]*)\)`)

var term = regexp.MustCompile(`^(-?(?:\d+\.?\d*|\.\d+))(px)?$`)

// sumOf works out "a op b op c" from the left, with * and / before + and -, where every term is a number or
// pixels. ok is false for anything else.
func sumOf(expression string) (string, bool) {
	fields := strings.Fields(expression)
	if len(fields) == 0 || len(fields)%2 == 0 {
		return "", false
	}
	type amount struct {
		n  float64
		px bool
	}
	read := func(s string) (amount, bool) {
		m := term.FindStringSubmatch(s)
		if m == nil {
			return amount{}, false
		}
		n, _ := strconv.ParseFloat(m[1], 64)
		return amount{n, m[2] != ""}, true
	}
	first, ok := read(fields[0])
	if !ok {
		return "", false
	}
	// The products, then their sum.
	products := []amount{first}
	signs := []float64{1}
	for i := 1; i < len(fields); i += 2 {
		next, ok := read(fields[i+1])
		if !ok {
			return "", false
		}
		last := &products[len(products)-1]
		switch fields[i] {
		case "*":
			if last.px && next.px {
				return "", false
			}
			last.n, last.px = last.n*next.n, last.px || next.px
		case "/":
			if next.px || next.n == 0 {
				return "", false
			}
			last.n /= next.n
		case "+", "-":
			products = append(products, next)
			signs = append(signs, map[string]float64{"+": 1, "-": -1}[fields[i]])
		default:
			return "", false
		}
	}
	total := amount{px: products[0].px}
	for i, p := range products {
		if p.px != total.px {
			return "", false
		}
		total.n += signs[i] * p.n
	}
	if total.px {
		return trimmed(total.n) + "px", true
	}
	return trimmed(total.n), true
}
