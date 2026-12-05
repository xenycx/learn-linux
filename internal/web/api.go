package web

import (
	"encoding/json"
	"net/http"
	"regexp"

	"github.com/xenycx/learn-linux/internal/learn"
)

func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return false
	}
	return true
}

func writeOK(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"ok":true}`))
}

var conceptIDRe = regexp.MustCompile(`^.{1,80}$`)

func (s *Server) apiAttempt(w http.ResponseWriter, r *http.Request) {
	u := UserOf(r)
	if u == nil {
		http.Error(w, "sign in first", http.StatusUnauthorized)
		return
	}
	var b struct {
		Key      string   `json:"key"`
		Passed   bool     `json:"passed"`
		Hints    int      `json:"hints"`
		Concepts []string `json:"concepts"`
	}
	if !readJSON(w, r, &b) {
		return
	}
	if !learn.ValidAttemptKey(b.Key) || b.Hints < 0 || b.Hints > 5 || len(b.Concepts) > 20 {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	for _, c := range b.Concepts {
		if !conceptIDRe.MatchString(c) {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
	}
	if err := s.Learn.RecordAttempt(r.Context(), u.ID, b.Key, b.Passed, b.Hints, b.Concepts); err != nil {
		s.fail(w, r, err)
		return
	}
	writeOK(w)
}

func (s *Server) apiProgress(w http.ResponseWriter, r *http.Request) {
	u := UserOf(r)
	if u == nil {
		http.Error(w, "sign in first", http.StatusUnauthorized)
		return
	}
	var b struct {
		DayID  int    `json:"dayId"`
		Status string `json:"status"`
	}
	if !readJSON(w, r, &b) {
		return
	}
	if b.DayID <= 0 || (b.Status != "started" && b.Status != "completed") {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if err := s.Learn.SetDayStatus(r.Context(), u.ID, b.DayID, b.Status); err != nil {
		s.fail(w, r, err)
		return
	}
	writeOK(w)
}

func (s *Server) apiMerge(w http.ResponseWriter, r *http.Request) {
	u := UserOf(r)
	if u == nil {
		http.Error(w, "sign in first", http.StatusUnauthorized)
		return
	}
	var g learn.GuestData
	if !readJSON(w, r, &g) {
		return
	}
	if err := s.Learn.MergeGuest(r.Context(), u.ID, g); err != nil {
		s.fail(w, r, err)
		return
	}
	writeOK(w)
}
