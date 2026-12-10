package web

// The Oracle SQL subject: the learner's database account and the lab's
// network (a Wisp proxy that only opens the database).

import (
	"context"
	"crypto/subtle"
	"log"
	"net/http"

	"github.com/coder/websocket"
	"github.com/xenycx/learn-linux/internal/i18n"
	"github.com/xenycx/learn-linux/internal/learn"
)

// oracleSubject says whether a subject's lab needs the Oracle database.
func (s *Server) oracleSubject(ctx context.Context, id string) bool {
	sub, _ := s.Learn.SubjectByID(ctx, id)
	return sub != nil && sub.Practice == "oracle"
}

// oracleLab says whether a course's lab needs the Oracle database.
func (s *Server) oracleLab(ctx context.Context, c *learn.Course) bool {
	sub, _ := s.Learn.SubjectByID(ctx, c.SubjectID)
	return learn.PracticeOf(*c, sub) == "oracle"
}

// oracleText: the terminal lines about the database (English, like the
// rest of the terminal): signed in, guest, database down.
func oracleText() []string {
	return []string{i18n.T("en", "labOracle"), i18n.T("en", "labOracleGuest"), i18n.T("en", "labOracleDown")}
}

func (s *Server) oracleRoutes() {
	m := s.mux
	m.HandleFunc("GET /lab/net", s.labNet)
	m.HandleFunc("GET /api/oracle/account", s.apiOracleAccount)
	m.HandleFunc("POST /api/oracle/reset", s.apiOracleReset)
}

// labNet is the lab's network. Signed-in learners (the browser lab) or the
// lab helper (with the key) only.
func (s *Server) labNet(w http.ResponseWriter, r *http.Request) {
	if !s.Oracle.Enabled() {
		http.Error(w, "no lab network", http.StatusNotFound)
		return
	}
	key := r.URL.Query().Get("k")
	internal := key != "" && s.LabNetKey != "" && subtle.ConstantTimeCompare([]byte(key), []byte(s.LabNetKey)) == 1
	if !internal && s.Auth.FromRequest(r) == nil {
		http.Error(w, "sign in first", http.StatusUnauthorized)
		return
	}
	// The browser sends the page's Origin; the library refuses other sites.
	ws, err := websocket.Accept(w, r, nil)
	if err != nil {
		log.Printf("lab net: %v", err)
		return
	}
	defer ws.CloseNow()
	s.Oracle.Serve(r.Context(), ws)
}

func (s *Server) apiOracleAccount(w http.ResponseWriter, r *http.Request) {
	u := UserOf(r)
	switch {
	case !s.Oracle.Enabled():
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "no database"})
		return
	case u == nil:
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "sign in"})
		return
	}
	c, err := s.Oracle.Account(r.Context(), u.ID)
	if err != nil {
		log.Printf("oracle account %s: %v", u.ID, err)
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": "the database is not answering"})
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) apiOracleReset(w http.ResponseWriter, r *http.Request) {
	u := UserOf(r)
	if !s.Oracle.Enabled() || u == nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "no database"})
		return
	}
	c, err := s.Oracle.Reset(r.Context(), u.ID)
	if err != nil {
		log.Printf("oracle reset %s: %v", u.ID, err)
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": "the database is not answering"})
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, c)
}
