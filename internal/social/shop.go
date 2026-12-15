package social

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/xenycx/learn-linux/internal/crew"
	"github.com/xenycx/learn-linux/internal/db"
)

// Shop items. Streak items are used up; looks (terminal themes, profile
// frames) are owned once and then worn or taken off for free.
const (
	ItemFreeze = "freeze"
	ItemRescue = "rescue"
	ItemRepair = "repair"

	PriceFreeze    = 75  // one streak freeze (about two days of work)
	PriceRescueDay = 90  // per missed day a rescue fills (more than a freeze bought ahead)
	PriceRepair    = 100 // bring a broken streak back today

	ShopFreezeCap = 3 // freezes you can hold when buying
	RescueMaxDays = 5 // a rescue fills at most this many missed days
)

// Item is one thing for sale.
type Item struct {
	ID    string
	Group string // streak, term, cursor, frame, banner, backdrop, flair
	Price int
	Color string // swatch
}

// Catalog is every item for sale, in shop order.
func ShopCatalog() []Item {
	out := []Item{{ID: ItemFreeze, Group: "streak", Price: PriceFreeze, Color: "#8cc3ff"}}
	for _, t := range TermThemes {
		out = append(out, Item{ID: "term-" + t.Name, Group: "term", Price: t.Price, Color: t.Cursor})
	}
	for _, c := range Cursors {
		out = append(out, Item{ID: "cursor-" + c, Group: "cursor", Price: PriceCursor, Color: "#ffb547"})
	}
	for _, f := range crew.FamilyOrder {
		out = append(out, Item{ID: "frame-" + f, Group: "frame", Price: PriceFrame, Color: crew.Families[f]})
	}
	for _, f := range FrameStyles {
		out = append(out, Item{ID: "frame-" + f.Name, Group: "frame", Price: f.Price, Color: f.Color})
	}
	for _, f := range Flairs {
		out = append(out, Item{ID: "flair-" + f.Name, Group: "flair", Price: f.Price, Color: f.Color})
	}
	for _, b := range Banners {
		if b.Price > 0 {
			out = append(out, Item{ID: "banner-" + b.Name, Group: "banner", Price: b.Price, Color: "#ffb547"})
		}
	}
	for _, b := range Backdrops {
		if b.Price > 0 {
			out = append(out, Item{ID: "backdrop-" + b.Name, Group: "backdrop", Price: b.Price, Color: "#ffb547"})
		}
	}
	return out
}

var catalogByID = func() map[string]Item {
	m := map[string]Item{}
	for _, it := range ShopCatalog() {
		m[it.ID] = it
	}
	return m
}()

// ItemByID finds a catalog item.
func ItemByID(id string) (Item, bool) {
	it, ok := catalogByID[id]
	return it, ok
}

// FrameColor is the ring colour of a frame item id ("" when none).
func FrameColor(id string) string {
	f, ok := strings.CutPrefix(id, "frame-")
	if !ok {
		return ""
	}
	if st, ok := frameStyle(f); ok {
		return st.Color
	}
	return crew.Families[f]
}

// Shop errors the page can explain.
var (
	ErrFull    = errors.New("freezes full")
	ErrOwned   = errors.New("already owned")
	ErrNotNow  = errors.New("not available now")
	ErrUnknown = errors.New("unknown item")
)

// StreakOffer is what the streak can use right now.
type StreakOffer struct {
	Freezes    int
	RescueDays int // missed days a rescue would fill (0: none needed or too late)
	RescueLen  int // the streak a rescue saves
	RepairOpen bool
	RepairLen  int
}

// RescuePrice is the cost of a rescue.
func (o StreakOffer) RescuePrice() int { return o.RescueDays * PriceRescueDay }

// OfferOf reads what the streak can buy today.
func OfferOf(s Streak, today Date, now time.Time) StreakOffer {
	o := StreakOffer{Freezes: s.Freezes}
	if s.LastDay != nil && s.Current > 0 {
		gap := DaysBetween(*s.LastDay, today) - 1 // missed days
		if need := gap - s.Freezes; gap > 0 && need > 0 && need <= RescueMaxDays {
			o.RescueDays, o.RescueLen = need, s.Current
		}
	}
	if s.BrokenLen >= RepairMinLen && s.BrokenDay != nil && DaysBetween(*s.BrokenDay, today) == 0 {
		o.RepairOpen, o.RepairLen = true, s.BrokenLen
	}
	return o
}

// Bought says what a purchase did.
type Bought struct {
	Balance int
	Freezes int
	Streak  int // the streak after a rescue or repair
}

// Buy spends coins on an item, all in q (a transaction).
func Buy(ctx context.Context, q db.Q, userID, item, tz string) (Bought, error) {
	var out Bought
	now := time.Now()
	today := DayOf(now, Loc(tz))
	lockStreak := func() (Streak, error) {
		if _, err := q.Exec(ctx, `insert into streaks (user_id) values ($1) on conflict do nothing`, userID); err != nil {
			return Streak{}, err
		}
		return scanStreak(q.QueryRow(ctx, `select `+streakCols+` from streaks where user_id = $1 for update`, userID))
	}
	switch item {
	case ItemFreeze:
		s, err := lockStreak()
		if err != nil {
			return out, err
		}
		if s.Freezes >= ShopFreezeCap {
			return out, ErrFull
		}
		if out.Balance, err = spend(ctx, q, userID, PriceFreeze, item); err != nil {
			return out, err
		}
		s.Freezes++
		out.Freezes, out.Streak = s.Freezes, Show(s, today, now).Current
		return out, saveStreak(ctx, q, userID, s)
	case ItemRescue:
		s, err := lockStreak()
		if err != nil {
			return out, err
		}
		o := OfferOf(s, today, now)
		if o.RescueDays == 0 {
			return out, ErrNotNow
		}
		if out.Balance, err = spend(ctx, q, userID, o.RescuePrice(), item); err != nil {
			return out, err
		}
		// The freezes cover the gap; the next active day spends them.
		s.Freezes += o.RescueDays
		out.Freezes, out.Streak = s.Freezes, Show(s, today, now).Current
		return out, saveStreak(ctx, q, userID, s)
	case ItemRepair:
		s, err := lockStreak()
		if err != nil {
			return out, err
		}
		if !OfferOf(s, today, now).RepairOpen {
			return out, ErrNotNow
		}
		if out.Balance, err = spend(ctx, q, userID, PriceRepair, item); err != nil {
			return out, err
		}
		s.Current += s.BrokenLen
		s.BrokenLen, s.BrokenDay = 0, nil
		s.RepairedAt = &now
		if s.Current > s.Longest {
			s.Longest = s.Current
		}
		out.Freezes, out.Streak = s.Freezes, s.Current
		if _, _, err := insertActivity(ctx, q, userID, Event{Kind: StreakRepaired, At: now, Data: map[string]any{"length": s.Current, "bought": true}}, today, false); err != nil {
			return out, err
		}
		return out, saveStreak(ctx, q, userID, s)
	}
	it, ok := ItemByID(item)
	if !ok || it.Group == "streak" {
		return out, ErrUnknown
	}
	tag, err := q.Exec(ctx, `insert into owned_items (user_id, item, price) values ($1, $2, $3) on conflict do nothing`, userID, it.ID, it.Price)
	if err != nil {
		return out, err
	}
	if tag.RowsAffected() == 0 {
		return out, ErrOwned
	}
	if out.Balance, err = spend(ctx, q, userID, it.Price, it.ID); err != nil {
		return out, err
	}
	// Wear it right away.
	return out, Equip(ctx, q, userID, it.ID)
}

// Owned lists the looks a learner owns.
func Owned(ctx context.Context, q db.Q, userID string) map[string]bool {
	out := map[string]bool{}
	rows, err := q.Query(ctx, `select item from owned_items where user_id = $1`, userID)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var s string
		if rows.Scan(&s) == nil {
			out[s] = true
		}
	}
	return out
}

// Equip wears an owned (or free) look, or takes a group off ("term-",
// "cursor-", "frame-", "banner-", "backdrop-" or "flair-" with no name).
func Equip(ctx context.Context, q db.Q, userID, item string) error {
	col, val := "", ""
	switch {
	case item == "term-", item == "cursor-", item == "frame-", item == "banner-", item == "backdrop-", item == "flair-":
		col = strings.TrimSuffix(item, "-")
	case FreeLook(item):
		col, _, _ = strings.Cut(item, "-")
		val = item
	default:
		it, ok := ItemByID(item)
		if !ok || it.Group == "streak" {
			return ErrUnknown
		}
		var owned bool
		if err := q.QueryRow(ctx, `select exists(select 1 from owned_items where user_id = $1 and item = $2)`, userID, item).Scan(&owned); err != nil {
			return err
		}
		if !owned {
			return ErrNotNow
		}
		col, val = it.Group, item
	}
	if col != "frame" {
		val = strings.TrimPrefix(val, col+"-")
	}
	_, err := q.Exec(ctx, `insert into wallets (user_id, `+col+`) values ($1, $2) on conflict (user_id) do update set `+col+` = $2, updated_at = now()`, userID, val)
	return err
}
