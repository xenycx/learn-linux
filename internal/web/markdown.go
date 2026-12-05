package web

import (
	"bytes"
	"html"
	"html/template"
	"strings"

	"github.com/xenycx/learn-linux/internal/crew"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/renderer"
	ghtml "github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/util"
)

// AI-written text: raw HTML is dropped and unsafe links are removed
// (goldmark's default without WithUnsafe). Inline code that starts with a
// known command becomes a chip: click it and it is typed into the terminal.
var md = newMD(false)

// mdStatic draws chips as plain labels, for text that sits inside a button
// (quiz answers): a button inside a button is split apart by the browser.
var mdStatic = newMD(true)

func newMD(static bool) goldmark.Markdown {
	return goldmark.New(
		goldmark.WithExtensions(extension.Table, extension.Strikethrough),
		goldmark.WithRendererOptions(
			ghtml.WithXHTML(),
			renderer.WithNodeRenderers(util.Prioritized(chipRenderer{static}, 100)),
		),
	)
}

type chipRenderer struct{ static bool }

func (cr chipRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(ast.KindCodeSpan, func(w util.BufWriter, src []byte, n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		var b bytes.Buffer
		for c := n.FirstChild(); c != nil; c = c.NextSibling() {
			if t, ok := c.(*ast.Text); ok {
				b.Write(t.Segment.Value(src))
			} else if t, ok := c.(*ast.String); ok {
				b.Write(t.Value)
			}
		}
		code := b.String()
		first := strings.Fields(code)
		if len(first) > 0 && crew.Known(first[0]) {
			name := first[0]
			tag := `button type="button" data-type="` + html.EscapeString(code) + `"`
			end := `button`
			if cr.static {
				tag, end = `span`, `span`
			}
			_, _ = w.WriteString(`<` + tag + ` class="chip" style="--rib:` + crew.Get(name).Color() + `">`)
			_, _ = w.WriteString(string(crew.Face(name, 18)))
			_, _ = w.WriteString(`<code>` + html.EscapeString(code) + `</code></` + end + `>`)
			return ast.WalkSkipChildren, nil
		}
		_, _ = w.WriteString(`<code>` + html.EscapeString(code) + `</code>`)
		return ast.WalkSkipChildren, nil
	})
}

func markdown(src string) template.HTML { return render(md, src) }

func markdownStatic(src string) template.HTML { return render(mdStatic, src) }

func render(m goldmark.Markdown, src string) template.HTML {
	var b bytes.Buffer
	if err := m.Convert([]byte(src), &b); err != nil {
		return template.HTML(html.EscapeString(src))
	}
	return template.HTML(b.String())
}
