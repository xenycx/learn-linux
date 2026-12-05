package workbook

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Every stored workbook must parse, validate and survive a round trip.
func TestStoredWorkbooks(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL not set")
	}
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	rows, err := pool.Query(context.Background(), `select id, workbook from course_days where workbook is not null`)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for rows.Next() {
		var id int
		var wbs map[string]json.RawMessage
		if err := rows.Scan(&id, &wbs); err != nil {
			t.Fatal(err)
		}
		for lang, raw := range wbs {
			w, err := Parse(raw)
			if err != nil {
				t.Errorf("day %d %s: %v", id, lang, err)
				continue
			}
			again, _ := json.Marshal(w)
			var a, b any
			_ = json.Unmarshal(raw, &a)
			_ = json.Unmarshal(again, &b)
			ja, _ := json.Marshal(a)
			jb, _ := json.Marshal(b)
			if string(ja) != string(jb) {
				t.Errorf("day %d %s: round trip changed the workbook", id, lang)
			}
			tr, err := WithProse(*w, map[string]string{"title": "X", "sections.0.markdown": "Y"})
			if err != nil || tr.Title != "X" {
				t.Errorf("day %d: WithProse failed: %v", id, err)
			}
			n++
		}
	}
	t.Logf("%d workbooks ok", n)
}
