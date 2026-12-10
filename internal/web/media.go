package web

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/xenycx/learn-linux/internal/db"
	"github.com/xenycx/learn-linux/internal/i18n"
	_ "golang.org/x/image/webp"
)

// Uploaded profile pictures and banners live in user_media. users.avatar and
// users.banner_img point at /media/{kind}/{id}?v={unix}, so every page that
// shows them picks them up, and the ?v busts the year-long cache.

const (
	maxAvatar  = 2 << 20
	maxBanner  = 3 << 20
	maxMediaPx = 4096
)

var mediaKinds = map[string]int{"avatar": maxAvatar, "banner": maxBanner}

func (s *Server) mediaRoutes() {
	m := s.mux
	m.HandleFunc("GET /media/{kind}/{id}", s.serveMedia)
	for _, l := range i18n.Langs {
		m.HandleFunc("POST /"+l+"/me/media", s.lang(l, s.mediaPost))
	}
}

func (s *Server) serveMedia(w http.ResponseWriter, r *http.Request) {
	kind, id := r.PathValue("kind"), r.PathValue("id")
	if _, ok := mediaKinds[kind]; !ok {
		http.NotFound(w, r)
		return
	}
	var mime string
	var data []byte
	err := s.DB.QueryRow(r.Context(), `select mime, data from user_media where user_id = $1 and kind = $2`, id, kind).Scan(&mime, &data)
	if db.NotFound(err) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	h := w.Header()
	h.Set("Content-Type", mime)
	h.Set("Content-Length", strconv.Itoa(len(data)))
	h.Set("Cache-Control", "public, max-age=31536000, immutable")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	if r.Method == http.MethodHead {
		return
	}
	_, _ = w.Write(data)
}

var errMediaType = errors.New("mediaType")
var errMediaBig = errors.New("mediaBig")
var errMediaSize = errors.New("mediaSize")

// checkImage sniffs the bytes and checks the size in pixels.
func checkImage(data []byte) (string, error) {
	mime := http.DetectContentType(data)
	switch mime {
	case "image/png", "image/jpeg", "image/gif", "image/webp":
	default:
		return "", errMediaType
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || "image/"+format != mime {
		return "", errMediaType
	}
	if cfg.Width < 16 || cfg.Height < 16 || cfg.Width > maxMediaPx || cfg.Height > maxMediaPx {
		return "", errMediaSize
	}
	return mime, nil
}

// mediaPost uploads or removes the avatar or the banner.
func (s *Server) mediaPost(w http.ResponseWriter, r *http.Request, lang string) {
	ctx := r.Context()
	u := UserOf(r)
	if u == nil {
		signInFirst(w, r, lang)
		return
	}
	back := func(q string) { http.Redirect(w, r, "/me/settings?"+q+"#media", http.StatusSeeOther) }
	r.Body = http.MaxBytesReader(w, r.Body, maxBanner+64<<10)
	if err := r.ParseMultipartForm(maxBanner + 64<<10); err != nil {
		back("err=mediaBig")
		return
	}
	kind := r.FormValue("kind")
	limit, ok := mediaKinds[kind]
	if !ok {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if r.FormValue("do") == "remove" {
		if _, err := s.DB.Exec(ctx, `delete from user_media where user_id = $1 and kind = $2`, u.ID, kind); err != nil {
			s.fail(w, r, err)
			return
		}
		q := `update users set banner_img = '' where id = $1`
		if kind == "avatar" {
			q = `update users set avatar = oauth_avatar where id = $1`
		}
		if _, err := s.DB.Exec(ctx, q, u.ID); err != nil {
			s.fail(w, r, err)
			return
		}
		back("saved=media")
		return
	}
	f, hdr, err := r.FormFile("file")
	if err != nil {
		back("err=mediaType")
		return
	}
	defer f.Close()
	if hdr.Size > int64(limit) {
		back("err=mediaBig")
		return
	}
	data, err := io.ReadAll(io.LimitReader(f, int64(limit)+1))
	if err != nil || len(data) > limit {
		back("err=mediaBig")
		return
	}
	mime, err := checkImage(data)
	if err != nil {
		back("err=" + err.Error())
		return
	}
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `insert into user_media (user_id, kind, mime, data) values ($1, $2, $3, $4)
		on conflict (user_id, kind) do update set mime = $3, data = $4, updated_at = now()`, u.ID, kind, mime, data); err != nil {
		s.fail(w, r, err)
		return
	}
	url := fmt.Sprintf("/media/%s/%s?v=%d", kind, u.ID, time.Now().Unix())
	q := `update users set banner_img = $2 where id = $1`
	if kind == "avatar" {
		// A custom picture shows even when "crew face" was picked before.
		q = `update users set avatar = $2, avatar_kind = 'oauth' where id = $1`
	}
	if _, err := tx.Exec(ctx, q, u.ID, url); err != nil {
		s.fail(w, r, err)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		s.fail(w, r, err)
		return
	}
	back("saved=media")
}
