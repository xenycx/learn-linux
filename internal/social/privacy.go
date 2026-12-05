package social

import (
	"context"
	"encoding/json"

	"github.com/xenycx/learn-linux/internal/db"
)

// Level is who can see a part of a profile.
type Level string

const (
	Off     Level = "off"
	Friends Level = "friends" // people who follow each other
	Public  Level = "public"
)

func (l Level) ok() bool { return l == Off || l == Friends || l == Public }

// Settings are the learner's privacy and notification choices (user_settings.value).
type Settings struct {
	Profile bool  `json:"profile"` // the public profile page exists
	Courses Level `json:"courses"`
	Badges  Level `json:"badges"`
	Certs   Level `json:"certs"`
	Heatmap Level `json:"heatmap"`
	Feed    Level `json:"feed"`
	Skills  Level `json:"skills"`
	Crew    Level `json:"crew"`
	Boards  bool  `json:"boards"`  // appear in leaderboards
	Follows bool  `json:"follows"` // allow follows
	Kudos   bool  `json:"kudos"`   // allow kudos
	GitHub  bool  `json:"github"`  // show the GitHub link
	// Notifications, per kind; missing means on.
	Mute map[string]bool `json:"mute,omitempty"`
	// Pinned toasts already shown (for the backfill summary).
	BackfillSeen bool `json:"backfillSeen,omitempty"`
}

// Defaults: private by default, proud by choice.
func Defaults() Settings {
	return Settings{Courses: Public, Badges: Public, Certs: Public, Heatmap: Public, Feed: Friends, Skills: Off, Crew: Public,
		Follows: true, Kudos: true}
}

// Fix fills unknown or missing levels with the defaults.
func (s Settings) Fix() Settings {
	d := Defaults()
	for _, p := range []struct{ v, def *Level }{{&s.Courses, &d.Courses}, {&s.Badges, &d.Badges}, {&s.Certs, &d.Certs},
		{&s.Heatmap, &d.Heatmap}, {&s.Feed, &d.Feed}, {&s.Skills, &d.Skills}, {&s.Crew, &d.Crew}} {
		if !p.v.ok() {
			*p.v = *p.def
		}
	}
	return s
}

// Part names a piece of the profile.
type Part string

const (
	PartProfile Part = "profile"
	PartCourses Part = "courses"
	PartBadges  Part = "badges"
	PartCerts   Part = "certs"
	PartHeatmap Part = "heatmap"
	PartFeed    Part = "feed"
	PartSkills  Part = "skills"
	PartCrew    Part = "crew"
)

func (s Settings) level(p Part) Level {
	switch p {
	case PartProfile:
		return Public
	case PartCourses:
		return s.Courses
	case PartBadges:
		return s.Badges
	case PartCerts:
		return s.Certs
	case PartHeatmap:
		return s.Heatmap
	case PartFeed:
		return s.Feed
	case PartSkills:
		return s.Skills
	case PartCrew:
		return s.Crew
	}
	return Off
}

// Relation is how the viewer stands to the owner.
type Relation int

const (
	Stranger Relation = iota // signed out, or no follow both ways
	Friend                   // they follow each other
	Self
	Blocked // either one blocked the other
)

// Visible is the one rule every page uses: may this viewer see this part?
// Admins get no special view here; they use admin pages.
func Visible(rel Relation, owner Settings, banned bool, p Part) bool {
	switch rel {
	case Self:
		return true
	case Blocked:
		return false
	}
	if !owner.Profile || banned {
		return false
	}
	switch owner.Fix().level(p) {
	case Public:
		return true
	case Friends:
		return rel == Friend
	}
	return false
}

// PublicFlag is activity.public for a new event of this owner.
func PublicFlag(s Settings, banned bool) bool {
	return s.Profile && !banned && s.Fix().Feed == Public
}

// LoadSettings reads a learner's settings (defaults when none).
func LoadSettings(ctx context.Context, q db.Q, userID string) Settings {
	var raw []byte
	s := Defaults()
	if err := q.QueryRow(ctx, `select value from user_settings where user_id = $1`, userID).Scan(&raw); err == nil {
		_ = json.Unmarshal(raw, &s)
	}
	return s.Fix()
}

// SaveSettings stores the settings and re-marks the learner's past events.
func SaveSettings(ctx context.Context, q db.Q, userID string, s Settings) error {
	s = s.Fix()
	b, _ := json.Marshal(s)
	if _, err := q.Exec(ctx, `insert into user_settings (user_id, value) values ($1, $2) on conflict (user_id) do update set value = $2, updated_at = now()`, userID, b); err != nil {
		return err
	}
	var banned bool
	_ = q.QueryRow(ctx, `select social_banned from users where id = $1`, userID).Scan(&banned)
	_, err := q.Exec(ctx, `update activity set public = $2 where user_id = $1 and public <> $2`, userID, PublicFlag(s, banned))
	return err
}
