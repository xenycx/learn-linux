package web

import (
	"context"
	"errors"
	"strconv"

	"github.com/xenycx/learn-linux/internal/autopilot"
)

// PilotOf adapts the autopilot to what the admin needs.
func PilotOf(a *autopilot.Autopilot) Autopilot { return pilot{a} }

type pilot struct{ a *autopilot.Autopilot }

func (p pilot) Status(ctx context.Context) (any, error) { return p.a.Status(ctx) }

func (p pilot) Toggle(ctx context.Context, on bool) error {
	_, err := p.a.SaveSettings(ctx, func(s *autopilot.Settings) { s.Enabled = on })
	return err
}

func (p pilot) RunNow(ctx context.Context) (string, error) { return p.a.RunNow(ctx) }

func (p pilot) Save(ctx context.Context, f map[string]string, enabled, translate, autoPublish bool) error {
	budget, err := strconv.ParseFloat(f["dailyBudgetUsd"], 64)
	if err != nil || budget < 0 || budget > 1000 {
		return errors.New("daily budget: 0 to 1000")
	}
	num := func(k string, lo, hi int) (int, error) {
		n, err := strconv.Atoi(f[k])
		if err != nil || n < lo || n > hi {
			return 0, errors.New(k + ": " + strconv.Itoa(lo) + " to " + strconv.Itoa(hi))
		}
		return n, nil
	}
	tick, err := num("tickMinutes", 1, 1440)
	if err != nil {
		return err
	}
	maxC, err := num("maxCourses", 0, 10000)
	if err != nil {
		return err
	}
	minD, err := num("minDays", 1, 60)
	if err != nil {
		return err
	}
	maxD, err := num("maxDays", 1, 60)
	if err != nil {
		return err
	}
	if maxD < minD {
		return errors.New("max days must be at least min days")
	}
	lang, rel := f["primaryLang"], f["release"]
	if lang != "en" && lang != "ka" {
		return errors.New("bad language")
	}
	if rel != "all" && rel != "on_complete" && rel != "daily" {
		return errors.New("bad release")
	}
	_, err = p.a.SaveSettings(ctx, func(s *autopilot.Settings) {
		s.DailyBudgetUsd, s.TickMinutes, s.MaxCourses, s.MinDays, s.MaxDays = budget, tick, maxC, minD, maxD
		s.PrimaryLang, s.Release, s.Enabled, s.Translate, s.AutoPublish = lang, rel, enabled, translate, autoPublish
	})
	return err
}
