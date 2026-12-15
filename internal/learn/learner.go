package learn

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/xenycx/learn-linux/internal/db"
)

// Concept is a concept with the learner's strength (0..5).
type Concept struct {
	ID       string
	Name     string
	Strength float64
}

func (s *Store) concepts(ctx context.Context, userID, where, order string, limit int) ([]Concept, error) {
	q := `select c.id, c.name, uc.strength from user_concepts uc join concepts c on c.id = uc.concept_id
		where uc.user_id = $1 and ` + where + ` order by ` + order
	if limit > 0 {
		q += ` limit ` + itoa(limit)
	}
	rows, err := s.DB.Query(ctx, q, userID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Concept, error) {
		var c Concept
		var st float32
		err := r.Scan(&c.ID, &c.Name, &st)
		c.Strength = float64(st)
		return c, err
	})
}

// WeakConcepts: low strength after practice.
func (s *Store) WeakConcepts(ctx context.Context, userID string) ([]Concept, error) {
	return s.concepts(ctx, userID, "uc.strength < 0.8", "uc.strength", 6)
}

// KnownConcepts: strength 0.8 and up, strongest first.
func (s *Store) KnownConcepts(ctx context.Context, userID string) ([]Concept, error) {
	return s.concepts(ctx, userID, "uc.strength >= 0.8", "uc.strength desc", 0)
}

type Review struct {
	ID        int
	Status    string
	Lang      string
	Concepts  []string
	CreatedAt time.Time
	Workbook  []byte
	SubjectID string // set by ReviewOf
}

func (s *Store) ReviewsOf(ctx context.Context, userID string) ([]Review, error) {
	rows, err := s.DB.Query(ctx, `select id, status, lang, concepts, created_at from review_workbooks where user_id = $1 order by id desc limit 20`, userID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Review, error) {
		var v Review
		err := r.Scan(&v.ID, &v.Status, &v.Lang, &v.Concepts, &v.CreatedAt)
		return v, err
	})
}

// ReviewOf is one review workbook of the learner (nil when not theirs).
func (s *Store) ReviewOf(ctx context.Context, userID string, id int) (*Review, error) {
	var v Review
	err := s.DB.QueryRow(ctx, `select id, status, lang, concepts, created_at, coalesce(workbook::text, '')::bytea, subject_id from review_workbooks where id = $1 and user_id = $2`, id, userID).
		Scan(&v.ID, &v.Status, &v.Lang, &v.Concepts, &v.CreatedAt, &v.Workbook, &v.SubjectID)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &v, nil
}

// CanRequestReview: nothing pending and fewer than 3 in a day.
func (s *Store) CanRequestReview(ctx context.Context, userID string) bool {
	var pending, today int
	_ = s.DB.QueryRow(ctx, `select count(*) filter (where status in ('queued','generating'))::int, count(*) filter (where created_at > now() - interval '1 day')::int
		from review_workbooks where user_id = $1`, userID).Scan(&pending, &today)
	return pending == 0 && today < 3
}

// CreateReview stores a review request; the caller enqueues write_review.
func (s *Store) CreateReview(ctx context.Context, userID, lang string, concepts []string) (int, error) {
	var id int
	err := s.DB.QueryRow(ctx, `insert into review_workbooks (user_id, lang, concepts) values ($1, $2, $3) returning id`, userID, lang, concepts).Scan(&id)
	return id, err
}

// CourseDone: days and completion time of the last one, for the certificate.
func (s *Store) CourseDone(ctx context.Context, userID string, courseID int) (total, done int, last time.Time, err error) {
	return s.CourseDoneQ(ctx, s.DB, userID, courseID)
}

// CourseDoneQ is CourseDone in q.
func (s *Store) CourseDoneQ(ctx context.Context, q db.Q, userID string, courseID int) (total, done int, last time.Time, err error) {
	var at *time.Time
	err = q.QueryRow(ctx, `select count(*)::int, count(p.day_id) filter (where p.status = 'completed')::int, max(p.completed_at)
		from course_days d left join progress p on p.day_id = d.id and p.user_id = $1 where d.course_id = $2`, userID, courseID).Scan(&total, &done, &at)
	if at != nil {
		last = *at
	}
	return
}

func itoa(n int) string {
	b := []byte{}
	if n == 0 {
		return "0"
	}
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

// Placement bank items, as stored in placement_banks.items[lang].
type PlacementQuiz struct {
	ID          string   `json:"id"`
	Question    string   `json:"question"`
	Options     []string `json:"options"`
	Answer      int      `json:"answer"`
	Explanation string   `json:"explanation"`
}

type PlacementTask struct {
	ID    string `json:"id"`
	Task  string `json:"task"`
	Setup string `json:"setup"`
	Check string `json:"check"`
}

type PlacementBank struct {
	Quizzes []PlacementQuiz `json:"quizzes"`
	Tasks   []PlacementTask `json:"tasks"`
}

// UsableBanks: written banks of published courses, by course id and language.
func (s *Store) UsableBanks(ctx context.Context) (map[int]map[string]PlacementBank, error) {
	rows, err := s.DB.Query(ctx, `select b.course_id, b.items from placement_banks b join courses c on c.id = b.course_id where c.published and b.version > 0`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int]map[string]PlacementBank{}
	for rows.Next() {
		var id int
		var items map[string]PlacementBank
		if err := rows.Scan(&id, &items); err != nil {
			return nil, err
		}
		out[id] = items
	}
	return out, rows.Err()
}

// LastCourse is the course the learner worked on last: the newest opened
// or passed day, or the newest exercise, quiz or day done. 0 when none.
func (s *Store) LastCourse(ctx context.Context, userID string) int {
	var id int
	_ = s.DB.QueryRow(ctx, `select course_id from (
			select d.course_id, p.updated_at as at from progress p join course_days d on d.id = p.day_id where p.user_id = $1
			union all
			select course_id, at from activity where user_id = $1 and course_id is not null and kind in ('exercise_passed', 'quiz_done', 'day_done')
		) x order by at desc limit 1`, userID).Scan(&id)
	return id
}
