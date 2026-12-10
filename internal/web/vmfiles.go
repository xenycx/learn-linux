package web

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// The lab files: the kernel (wasm, sent brotli when the browser takes it) and
// the Rocky image (read lazily with Range requests). They live in VM_DIR,
// outside the build.
var vmTypes = map[string]string{"unkernel.wasm": "application/wasm", "rocky9.erofs": "application/octet-stream", "oracle.erofs": "application/octet-stream"}

var rangeRe = regexp.MustCompile(`^bytes=(\d*)-(\d*)$`)

func (s *Server) serveVM(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("file")
	ctype, ok := vmTypes[name]
	if !ok {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	path := filepath.Join(s.Cfg.VMDir, name)
	st, err := os.Stat(path)
	if err != nil {
		http.Error(w, "lab file missing", http.StatusNotFound)
		return
	}
	size := st.Size()
	etag := fmt.Sprintf(`"%x-%x"`, size, st.ModTime().UnixMilli())
	h := w.Header()
	h.Set("Content-Type", ctype)
	h.Set("Accept-Ranges", "bytes")
	h.Set("ETag", etag)
	h.Set("Cache-Control", "public, max-age=86400")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	if rg := r.Header.Get("Range"); rg != "" {
		m := rangeRe.FindStringSubmatch(rg)
		var start, end int64
		switch {
		case m == nil:
			start, end = 1, 0
		case m[1] == "" && m[2] != "":
			n, _ := strconv.ParseInt(m[2], 10, 64)
			start, end = max(0, size-n), size-1
		default:
			start, _ = strconv.ParseInt(m[1], 10, 64)
			end = size - 1
			if m[2] != "" {
				e, _ := strconv.ParseInt(m[2], 10, 64)
				end = min(e, size-1)
			}
		}
		if m == nil || start > end {
			h.Set("Content-Range", fmt.Sprintf("bytes */%d", size))
			w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
			return
		}
		f, err := os.Open(path)
		if err != nil {
			http.Error(w, "lab file missing", http.StatusNotFound)
			return
		}
		defer f.Close()
		h.Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, size))
		h.Set("Content-Length", strconv.FormatInt(end-start+1, 10))
		w.WriteHeader(http.StatusPartialContent)
		if r.Method != http.MethodHead {
			_, _ = io.Copy(w, io.NewSectionReader(f, start, end-start+1))
		}
		return
	}
	if strings.HasSuffix(name, ".wasm") && strings.Contains(r.Header.Get("Accept-Encoding"), "br") {
		if bst, err := os.Stat(path + ".br"); err == nil {
			path, size = path+".br", bst.Size()
			h.Set("Content-Encoding", "br")
			h.Set("Vary", "Accept-Encoding")
		}
	}
	f, err := os.Open(path)
	if err != nil {
		http.Error(w, "lab file missing", http.StatusNotFound)
		return
	}
	defer f.Close()
	h.Set("Content-Length", strconv.FormatInt(size, 10))
	if r.Method != http.MethodHead {
		_, _ = io.Copy(w, f)
	}
}
