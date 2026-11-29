// Package letter makes a page of the app what a message can show. A mail program is no browser: it follows no
// stylesheet link, knows no CSS variable, no layer, no oklch() and little arithmetic, and runs no script. So the
// page's own stylesheet is written onto its elements, rule by rule, as the cascade has it, and what is left is said
// in the plain CSS every mail program reads.
//
// The inlining itself is github.com/customerio/go-juicer, a port of juice (what the JavaScript world inlines email
// with), held to juice's output and to a browser's cascade by its own tests. What is charter's is what stands
// between gsxui's stylesheet (Tailwind 4) and an inliner, each a mechanical step with a test of its own:
//
//   - before: a rule in a cascade layer is a rule (flatten), and a registered property has its initial value
//     (defaults), since an inliner reads neither @layer nor @property;
//   - after: a colour is red, green and blue (colours), arithmetic is done (sums), a rem is 16 px, a side named by
//     the direction of writing is named by where it is, and what no message keeps is gone (a script, a form, an
//     icon drawn in the markup, a class).
//
// It decides nothing about what the page says or how it looks: the page and its stylesheet do. It runs wherever
// Go does, so what a message will look like is a test with a page and a stylesheet in, and HTML out.
package letter

import (
	"net/url"
	"regexp"
	"strings"

	juicer "github.com/customerio/go-juicer"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Inline is page as a message shows it. base is the address the page is at, which its links are made whole
// against; sheet gives the text of a stylesheet the page links to, by the link's href ("" for one that is not
// there).
func Inline(page, base string, sheet func(href string) string) (string, error) {
	doc, err := html.Parse(strings.NewReader(page))
	if err != nil {
		return "", err
	}
	// The page's stylesheets, as text: those it links to, and those written into it (Vite's, under charter dev).
	var css strings.Builder
	var sheets []*html.Node
	walk(doc, func(n *html.Node) {
		switch {
		case n.DataAtom == atom.Link && strings.EqualFold(attr(n, "rel"), "stylesheet"):
			if sheet != nil {
				css.WriteString(sheet(attr(n, "href")))
				css.WriteString("\n")
			}
			sheets = append(sheets, n)
		case n.DataAtom == atom.Style:
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				css.WriteString(c.Data)
			}
			css.WriteString("\n")
			sheets = append(sheets, n)
		}
	})
	for _, n := range sheets {
		n.Parent.RemoveChild(n)
	}
	var plain strings.Builder
	if err := html.Render(&plain, doc); err != nil {
		return "", err
	}
	flat := flatten(css.String())
	inlined, err := juicer.Inline(plain.String(),
		juicer.ExtraCSS(defaults(flat)+flat),
		juicer.ResolveCSSVariables(true),
		juicer.RemoveStyleTags(true),
		juicer.InsertPreservedExtraCSS(false))
	if err != nil {
		return "", err
	}
	doc, err = html.Parse(strings.NewReader(inlined))
	if err != nil {
		return "", err
	}
	at, _ := url.Parse(base)
	rtl := false
	walk(doc, func(n *html.Node) {
		if n.DataAtom == atom.Html {
			rtl = strings.EqualFold(attr(n, "dir"), "rtl")
		}
	})
	tidy(doc, at, rtl)
	var out strings.Builder
	if err := html.Render(&out, doc); err != nil {
		return "", err
	}
	return out.String(), nil
}

func walk(n *html.Node, each func(*html.Node)) {
	if n.Type == html.ElementNode {
		each(n)
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		walk(c, each)
	}
}

func attr(n *html.Node, name string) string {
	for _, a := range n.Attr {
		if a.Key == name {
			return a.Val
		}
	}
	return ""
}

// flatten takes the rules out of their cascade layers: "@layer base{…}" is its rules, and a statement that only
// orders layers is nothing. Tailwind writes the layers in the order they apply, so in that order the rules stand
// as they would, layer by layer.
func flatten(css string) string {
	var out strings.Builder
	for {
		m := layerBlock.FindStringIndex(css)
		if m == nil {
			out.WriteString(css)
			break
		}
		out.WriteString(css[:m[0]])
		end := closing(css, m[1])
		if end < 0 {
			out.WriteString(css[m[1]:])
			break
		}
		// What is in the layer may have layers in it.
		out.WriteString(flatten(css[m[1]:end]))
		css = css[end+1:]
	}
	return layerOrder.ReplaceAllString(out.String(), "")
}

var (
	layerBlock = regexp.MustCompile(`@layer\s+[\w.-]+\s*\{`)
	layerOrder = regexp.MustCompile(`@layer\s+[\w., -]+;`)
)

// closing is where the block that opened just before from closes, -1 when it never does.
func closing(css string, from int) int {
	depth := 1
	for i := from; i < len(css); i++ {
		switch css[i] {
		case '{':
			depth++
		case '}':
			if depth--; depth == 0 {
				return i
			}
		}
	}
	return -1
}

// defaults is a rule that gives every element the initial value of each property the stylesheet registers
// (@property --tw-border-style{…initial-value:solid}): what a browser does for an element that sets none, and
// what "border-style: var(--tw-border-style)" then reads.
func defaults(css string) string {
	var rule strings.Builder
	for _, m := range property.FindAllStringSubmatch(css, -1) {
		if value := initial.FindStringSubmatch(m[2]); value != nil && strings.TrimSpace(value[1]) != "" {
			rule.WriteString(m[1] + ":" + strings.TrimSpace(value[1]) + ";")
		}
	}
	if rule.Len() == 0 {
		return ""
	}
	return "*{" + rule.String() + "}\n"
}

var (
	property = regexp.MustCompile(`@property\s+(--[\w-]+)\s*\{([^}]*)\}`)
	initial  = regexp.MustCompile(`initial-value\s*:\s*([^;]*)`)
)

// Elements no message keeps: what runs, what is pressed or filled in, what a mail program takes out (a drawing in
// the page's own markup), and what is for a browser alone.
var gone = map[atom.Atom]bool{
	atom.Script: true, atom.Link: true, atom.Style: true, atom.Template: true, atom.Noscript: true, atom.Svg: true,
	atom.Form: true, atom.Button: true, atom.Input: true, atom.Select: true, atom.Textarea: true, atom.Dialog: true,
	atom.Iframe: true, atom.Object: true, atom.Embed: true, atom.Base: true,
}

// tidy is what is done to the page once its styles are on its elements.
func tidy(n *html.Node, at *url.URL, rtl bool) {
	for c := n.FirstChild; c != nil; {
		next := c.NextSibling
		if c.Type == html.CommentNode || (c.Type == html.ElementNode && drop(c)) {
			n.RemoveChild(c)
		} else {
			tidy(c, at, rtl)
		}
		c = next
	}
	if n.Type != html.ElementNode {
		return
	}
	kept := n.Attr[:0]
	for _, a := range n.Attr {
		switch key := a.Key; {
		case key == "class", key == "id", key == "hidden", strings.HasPrefix(key, "data-"), strings.HasPrefix(key, "hx-"),
			strings.HasPrefix(key, "aria-"), strings.HasPrefix(key, "on"), key == "tabindex", key == "role":
			continue
		case key == "style":
			if a.Val = lowered(a.Val, rtl); a.Val == "" {
				continue
			}
		case (key == "href" || key == "src") && at != nil:
			// A link leads somewhere whoever reads it, wherever: its whole address.
			if to, err := at.Parse(a.Val); err == nil {
				a.Val = to.String()
			}
		}
		kept = append(kept, a)
	}
	n.Attr = kept
}

// drop reports whether an element is not in a message: one of those no message keeps, one that is not shown, and
// of what is above the page all but its title and how it is written.
func drop(n *html.Node) bool {
	if gone[n.DataAtom] {
		return true
	}
	if n.DataAtom == atom.Meta {
		return attr(n, "charset") == ""
	}
	for _, a := range n.Attr {
		if a.Key == "hidden" {
			return true
		}
		if a.Key == "style" && hidden.MatchString(a.Val) {
			return true
		}
	}
	return false
}

var hidden = regexp.MustCompile(`(^|;)\s*display\s*:\s*none\s*(;|$)`)
