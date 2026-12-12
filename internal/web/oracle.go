package web

// The Oracle SQL subject: the learner's database account and the lab's
// network (a Wisp proxy that only opens the database).

import (
	"context"
	"crypto/subtle"
	"fmt"
	"log"
	"net/http"
	"regexp"
	"time"

	"github.com/coder/websocket"
	"github.com/xenycx/learn-linux/internal/i18n"
	"github.com/xenycx/learn-linux/internal/learn"
	"github.com/xenycx/learn-linux/internal/oracle"
	"github.com/xenycx/learn-linux/internal/workbook"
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
	m.HandleFunc("POST /api/oracle/sql", s.apiOracleSQL)
	m.HandleFunc("POST /api/oracle/sql/warm", s.apiOracleWarm)
	m.HandleFunc("POST /api/oracle/sql/stop", s.apiOracleStop)
	m.HandleFunc("POST /api/oracle/sql/close", s.apiOracleClose)
	m.HandleFunc("POST /api/oracle/check", s.apiOracleCheck)
}

// ---------- the SQL window and query checks, run on the server ----------

var sidRe = regexp.MustCompile(`^[A-Za-z0-9-]{8,64}$`)

var stmtKinds = map[string]bool{"query": true, "dml": true, "ddl": true, "plsql": true, "plus": true, "tx": true}

// oracleUser: the signed-in learner, or an answer already written.
func (s *Server) oracleUser(w http.ResponseWriter, r *http.Request) string {
	u := UserOf(r)
	switch {
	case !s.Oracle.Enabled():
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "no database"})
		return ""
	case u == nil:
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "sign in"})
		return ""
	}
	return u.ID
}

func timing(w http.ResponseWriter, start time.Time) {
	w.Header().Set("Server-Timing", fmt.Sprintf("db;dur=%.1f", float64(time.Since(start).Microseconds())/1000))
	w.Header().Set("Cache-Control", "no-store")
}

func (s *Server) apiOracleSQL(w http.ResponseWriter, r *http.Request) {
	uid := s.oracleUser(w, r)
	if uid == "" {
		return
	}
	var b struct {
		Sid   string        `json:"sid"`
		DB    string        `json:"db"`
		Stmts []oracle.Stmt `json:"stmts"`
	}
	if !readJSON(w, r, &b) {
		return
	}
	if !sidRe.MatchString(b.Sid) || len(b.Stmts) == 0 || len(b.Stmts) > 300 {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	for _, st := range b.Stmts {
		if !stmtKinds[st.Kind] {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
	}
	start := time.Now()
	res, pending, err := s.Oracle.Run(r.Context(), uid, b.DB, b.Sid, b.Stmts)
	timing(w, start)
	if err != nil {
		log.Printf("oracle sql %s: %v", uid, err)
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": oracle.OraMessage(err)})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": res, "pending": pending})
}

func (s *Server) apiOracleWarm(w http.ResponseWriter, r *http.Request) {
	uid := s.oracleUser(w, r)
	if uid == "" {
		return
	}
	var b struct {
		Sid string `json:"sid"`
	}
	if !readJSON(w, r, &b) || !sidRe.MatchString(b.Sid) {
		return
	}
	start := time.Now()
	err := s.Oracle.Warm(r.Context(), uid, b.Sid)
	timing(w, start)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": oracle.OraMessage(err)})
		return
	}
	writeOK(w)
}

func (s *Server) apiOracleStop(w http.ResponseWriter, r *http.Request) {
	uid := s.oracleUser(w, r)
	if uid == "" {
		return
	}
	var b struct {
		Sid string `json:"sid"`
		DB  string `json:"db"`
	}
	if !readJSON(w, r, &b) || !sidRe.MatchString(b.Sid) {
		return
	}
	s.Oracle.Stop(uid, b.DB, b.Sid)
	writeOK(w)
}

// apiOracleClose: the page is going away (sendBeacon); its changes roll back.
func (s *Server) apiOracleClose(w http.ResponseWriter, r *http.Request) {
	uid := s.oracleUser(w, r)
	if uid == "" {
		return
	}
	var b struct {
		Sid string `json:"sid"`
	}
	if !readJSON(w, r, &b) || !sidRe.MatchString(b.Sid) {
		return
	}
	s.Oracle.CloseSessions(uid, b.Sid)
	writeOK(w)
}

// apiOracleCheck compares the learner's SELECT with the right one, both run
// in the learner's check session (committed rows only).
func (s *Server) apiOracleCheck(w http.ResponseWriter, r *http.Request) {
	uid := s.oracleUser(w, r)
	if uid == "" {
		return
	}
	var b struct {
		DB      string `json:"db"`
		Right   string `json:"right"`
		Query   string `json:"query"`
		Ordered bool   `json:"ordered"`
	}
	if !readJSON(w, r, &b) {
		return
	}
	right, q := workbook.CleanQuery(b.Right), workbook.CleanQuery(b.Query)
	if !workbook.IsQuery(right) {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if !workbook.IsQuery(q) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "why": "notquery"})
		return
	}
	start := time.Now()
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	const max = 20000
	got, err := s.Oracle.Rows(ctx, uid, b.DB, q, max)
	if err != nil {
		timing(w, start)
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "why": "error", "error": oracle.OraMessage(err)})
		return
	}
	want, err := s.Oracle.Rows(ctx, uid, b.DB, right, max)
	timing(w, start)
	if err != nil {
		log.Printf("oracle check %s: right query: %v", uid, err)
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "why": "right", "error": oracle.OraMessage(err)})
		return
	}
	writeJSON(w, http.StatusOK, workbook.CompareRows(got, want, b.Ordered))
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
