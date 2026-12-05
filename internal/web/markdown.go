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
var md = goldmark.New(
	goldmark.WithExtensions(extension.Table, extension.Strikethrough),
	goldmark.WithRendererOptions(
		ghtml.WithXHTML(),
		renderer.WithNodeRenderers(util.Prioritized(chipRenderer{}, 100)),
	),
)

type chipRenderer struct{}

func (chipRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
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
			_, _ = w.WriteString(`<button type="button" class="chip" data-type="` + html.EscapeString(code) + `" style="--rib:` + crew.Get(name).Color() + `">`)
			_, _ = w.WriteString(string(crew.Face(name, 18)))
			_, _ = w.WriteString(`<code>` + html.EscapeString(code) + `</code></button>`)
			return ast.WalkSkipChildren, nil
		}
		_, _ = w.WriteString(`<code>` + html.EscapeString(code) + `</code>`)
		return ast.WalkSkipChildren, nil
	})
}

func markdown(src string) template.HTML {
	var b bytes.Buffer
	if err := md.Convert([]byte(src), &b); err != nil {
		return template.HTML(html.EscapeString(src))
	}
	return template.HTML(b.String())
}
