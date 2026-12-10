// Package assets bundles web/js and web/css with esbuild when the server
// starts (about 200 ms) and serves the results from memory under /assets/
// with content-hashed names, so they can be cached forever.
package assets

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"net/http"
	"path"
	"path/filepath"
	"strings"
	"sync"

	"github.com/evanw/esbuild/pkg/api"
)

type file struct {
	body  []byte
	gz    []byte // gzipped body, for text files worth it
	ctype string
}

type Bundle struct {
	mu    sync.RWMutex
	files map[string]file   // "/assets/day-ABC.js" -> body
	names map[string]string // "day.js" -> "/assets/day-ABC.js"
	Root  string
	Dev   bool
}

var entries = []string{"web/js/site.ts", "web/js/day.ts", "web/js/placement.ts", "web/js/admin.ts", "web/js/editor.ts", "web/js/profile.ts", "web/js/shop.ts", "web/js/home.ts", "web/js/tutor.ts", "web/js/aiadd.ts", "web/css/app.css", "web/css/admin.css"}

// Build bundles everything. In dev it is called again when a file changes.
func Build(root string, dev bool) (*Bundle, error) {
	b := &Bundle{Root: root, Dev: dev}
	return b, b.build()
}

func (b *Bundle) build() error {
	var eps []string
	for _, e := range entries {
		eps = append(eps, filepath.Join(b.Root, e))
	}
	r := api.Build(api.BuildOptions{
		EntryPoints:       eps,
		Bundle:            true,
		Splitting:         true,
		Format:            api.FormatESModule,
		Outdir:            filepath.Join(b.Root, "out-assets"),
		EntryNames:        "[name]-[hash]",
		ChunkNames:        "c-[hash]",
		AssetNames:        "[name]-[hash]",
		Target:            api.ES2022,
		MinifyWhitespace:  !b.Dev,
		MinifyIdentifiers: !b.Dev,
		MinifySyntax:      !b.Dev,
		Sourcemap:         sourcemap(b.Dev),
		Loader:            map[string]api.Loader{".woff2": api.LoaderFile, ".wasm": api.LoaderFile},
		PublicPath:        "/assets/",
		Write:             false,
		Metafile:          true,
		NodePaths:         []string{filepath.Join(b.Root, "node_modules")},
		LogLevel:          api.LogLevelWarning,
	})
	if len(r.Errors) > 0 {
		msgs := api.FormatMessages(r.Errors, api.FormatMessagesOptions{Kind: api.ErrorMessage})
		return fmt.Errorf("assets: %s", strings.Join(msgs, "\n"))
	}
	files := map[string]file{}
	names := map[string]string{}
	for _, f := range r.OutputFiles {
		base := filepath.Base(f.Path)
		url := "/assets/" + base
		ff := file{body: f.Contents, ctype: ctype(base)}
		if !b.Dev && strings.HasPrefix(ff.ctype, "text/") && len(ff.body) > 1024 {
			ff.gz = gzipBytes(ff.body)
		}
		files[url] = ff
		// day-ABC123.js -> day.js
		if i := strings.LastIndex(base, "-"); i > 0 && !strings.HasPrefix(base, "c-") {
			ext := path.Ext(base)
			names[base[:i]+ext] = url
		}
	}
	b.mu.Lock()
	b.files, b.names = files, names
	b.mu.Unlock()
	return nil
}

func gzipBytes(b []byte) []byte {
	var buf bytes.Buffer
	zw, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	_, _ = zw.Write(b)
	_ = zw.Close()
	return buf.Bytes()
}

func sourcemap(dev bool) api.SourceMap {
	if dev {
		return api.SourceMapInline
	}
	return api.SourceMapNone
}

func ctype(name string) string {
	switch path.Ext(name) {
	case ".js":
		return "text/javascript; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".woff2":
		return "font/woff2"
	case ".wasm":
		return "application/wasm"
	case ".map":
		return "application/json"
	}
	return "application/octet-stream"
}

// Rebuild bundles again (dev: called before each page).
func (b *Bundle) Rebuild() error { return b.build() }

// URL is the hashed URL of an entry, for example URL("day.js").
func (b *Bundle) URL(name string) string {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.names[name]
}

// Fonts are the font URLs worth preloading.
func (b *Bundle) Fonts() []string {
	b.mu.RLock()
	defer b.mu.RUnlock()
	var out []string
	for u := range b.files {
		if strings.HasSuffix(u, ".woff2") && (strings.Contains(u, "latin-wdth") || strings.Contains(u, "georgian-wdth")) {
			out = append(out, u)
		}
	}
	return out
}

// ServeHTTP serves /assets/*.
func (b *Bundle) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b.mu.RLock()
	f, ok := b.files[r.URL.Path]
	b.mu.RUnlock()
	if !ok {
		http.NotFound(w, r)
		return
	}
	h := w.Header()
	h.Set("Content-Type", f.ctype)
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	if b.Dev {
		h.Set("Cache-Control", "no-cache")
	} else {
		h.Set("Cache-Control", "public, max-age=31536000, immutable")
	}
	h.Set("Vary", "Accept-Encoding")
	if f.gz != nil && AcceptsGzip(r) {
		h.Set("Content-Encoding", "gzip")
		_, _ = w.Write(f.gz)
		return
	}
	_, _ = w.Write(f.body)
}

// AcceptsGzip reports whether the client takes gzip.
func AcceptsGzip(r *http.Request) bool {
	return strings.Contains(r.Header.Get("Accept-Encoding"), "gzip")
}
