package learn

// Subject casts in the database (cast_families, cast_members). The crew
// package keeps them in memory: call LoadCasts after every change.

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"
	"github.com/xenycx/learn-linux/internal/crew"
)

// LoadCasts reads every subject cast into the crew package.
func (s *Store) LoadCasts(ctx context.Context) error {
	fams := map[string][]crew.Family{}
	rows, err := s.DB.Query(ctx, `select subject_id, key, title, colour from cast_families order by subject_id, position, key`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var sub string
		var f crew.Family
		if err := rows.Scan(&sub, &f.Key, &f.Title, &f.Colour); err != nil {
			rows.Close()
			return err
		}
		fams[sub] = append(fams[sub], f)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	mems := map[string][]crew.Member{}
	rows, err = s.DB.Query(ctx, `select subject_id, name, family, line, year, hidden from cast_members order by subject_id, position, name`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var m crew.Member
		if err := rows.Scan(&m.Subject, &m.Name, &m.Family, &m.Line, &m.Year, &m.Hidden); err != nil {
			return err
		}
		mems[m.Subject] = append(mems[m.Subject], m)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	crew.Load(fams, mems)
	return nil
}

// ReplaceCast swaps a subject's whole cast in one transaction, then reloads.
// Family colours come from crew.Palette when empty.
func (s *Store) ReplaceCast(ctx context.Context, subject string, fams []crew.Family, mems []crew.Member) error {
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `delete from cast_members where subject_id = $1`, subject); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `delete from cast_families where subject_id = $1`, subject); err != nil {
			return err
		}
		for i, f := range fams {
			if f.Colour == "" {
				f.Colour = crew.Palette[i%len(crew.Palette)]
			}
			t, _ := json.Marshal(f.Title)
			if _, err := tx.Exec(ctx, `insert into cast_families (subject_id, key, title, colour, position) values ($1, $2, $3, $4, $5)`, subject, f.Key, t, f.Colour, i); err != nil {
				return err
			}
		}
		for i, m := range mems {
			l, _ := json.Marshal(m.Line)
			if _, err := tx.Exec(ctx, `insert into cast_members (subject_id, name, family, line, year, hidden, position) values ($1, $2, $3, $4, $5, $6, $7)`,
				subject, m.Name, m.Family, l, m.Year, m.Hidden, i); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	return s.LoadCasts(ctx)
}
