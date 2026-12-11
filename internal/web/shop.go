package web

import (
	"context"
	"encoding/json"
	"errors"
	"html/template"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/xenycx/learn-linux/internal/i18n"
	"github.com/xenycx/learn-linux/internal/social"
)

func (s *Server) shopRoutes() {
	m := s.mux
	for _, l := range []string{"ka", "en"} {
		m.HandleFunc("GET /"+l+"/shop", s.lang(l, s.shopPage))
	}
	m.HandleFunc("POST /api/shop/buy", s.apiShopBuy)
	m.HandleFunc("POST /api/shop/equip", s.apiShopEquip)
	m.HandleFunc("GET /api/coins", s.apiCoins)
}

type shopItemView struct {
	social.Item
	Name, Text string
	Owned      bool
	On         bool          // worn now
	Vars       template.CSS  // terminal theme preview colours
	Class      string        // styled frame class
	Look       string        // the name without the group
	Light      bool          // a light terminal theme
	Chip       template.HTML // a name badge, drawn
}

type ledgerView struct {
	Delta int
	Label string
	At    time.Time
}

type shopView struct {
	SignedIn  bool
	Wallet    social.Wallet
	Today     int // coins earned today
	Streak    social.View
	Offer     social.StreakOffer
	Freeze    shopItemView
	Terms     []shopItemView
	Cursors   []shopItemView
	Frames    []shopItemView
	Default   template.CSS // the free theme's preview colours
	Have, All int          // looks owned and for sale
	Banners   []shopItemView
	Backdrops []shopItemView
	Flairs    []shopItemView
	Name      string // the viewer's shown name, for the name badge preview
	Ledger    []ledgerView
	Earn      []earnLine
	Avatar    string // the viewer's avatar, for the frame preview
	Handle    string
	FreezeCap,
	PriceRepair int
}

type earnLine struct {
	Label string
	Coins string
}

func itemName(lang, id string) string { return i18n.T(lang, "item."+id) }

func ledgerLabel(lang, reason string) string {
	if id, ok := strings.CutPrefix(reason, "buy:"); ok {
		return i18n.T(lang, "coinBought", itemName(lang, id))
	}
	return i18n.T(lang, "coin."+reason)
}

func (s *Server) ledgerViews(ctx context.Context, lang, userID string, n int) []ledgerView {
	lines, err := social.Ledger(ctx, s.DB, userID, n)
	if err != nil {
		return nil
	}
	out := make([]ledgerView, 0, len(lines))
	for _, l := range lines {
		out = append(out, ledgerView{Delta: l.Delta, Label: ledgerLabel(lang, l.Reason), At: l.At})
	}
	return out
}

func (s *Server) shopPage(w http.ResponseWriter, r *http.Request, lang string) {
	u := UserOf(r)
	ctx := r.Context()
	v := shopView{SignedIn: u != nil, FreezeCap: social.ShopFreezeCap, PriceRepair: social.PriceRepair}
	var owned map[string]bool
	if u != nil {
		var tz string
		_ = s.DB.QueryRow(ctx, `select tz, coalesce(handle, ''), coalesce(nullif(trim(name), ''), coalesce(handle, '')) from users where id = $1`, u.ID).Scan(&tz, &v.Handle, &v.Name)
		v.Wallet = social.LoadWallet(ctx, s.DB, u.ID)
		v.Today = social.EarnedToday(ctx, s.DB, u.ID, tz)
		st := social.LoadStreak(ctx, s.DB, u.ID)
		now := time.Now()
		today := social.DayOf(now, social.Loc(tz))
		v.Streak = social.Show(st, today, now)
		v.Offer = social.OfferOf(st, today, now)
		v.Ledger = s.ledgerViews(ctx, lang, u.ID, 30)
		v.Avatar = u.Avatar
		owned = social.Owned(ctx, s.DB, u.ID)
	}
	for _, it := range social.ShopCatalog() {
		iv := shopItemView{Item: it, Name: itemName(lang, it.ID), Text: i18n.T(lang, "item."+it.Group+".d"), Owned: owned[it.ID]}
		_, iv.Look, _ = strings.Cut(it.ID, "-")
		if it.Group != "streak" {
			v.All++
			if iv.Owned {
				v.Have++
			}
		}
		switch it.Group {
		case "streak":
			iv.Text = i18n.T(lang, "item.freeze.d")
			v.Freeze = iv
		case "term":
			iv.On = v.Wallet.Term == iv.Look
			t := social.TermThemeOf(iv.Look)
			iv.Vars, iv.Light = template.CSS(t.Vars()), t.Light()
			v.Terms = append(v.Terms, iv)
		case "cursor":
			iv.On = v.Wallet.Cursor == iv.Look
			v.Cursors = append(v.Cursors, iv)
		case "frame":
			iv.On = v.Wallet.Frame == it.ID
			iv.Class = social.FrameClass(it.ID)
			v.Frames = append(v.Frames, iv)
		case "banner":
			iv.On = v.Wallet.Banner == strings.TrimPrefix(it.ID, "banner-")
			v.Banners = append(v.Banners, iv)
		case "backdrop":
			iv.On = v.Wallet.Backdrop == strings.TrimPrefix(it.ID, "backdrop-")
			v.Backdrops = append(v.Backdrops, iv)
		case "flair":
			iv.On = v.Wallet.Flair == iv.Look
			f, _ := social.FlairOf(iv.Look)
			iv.Chip = flairChip(f, iv.Name)
			v.Flairs = append(v.Flairs, iv)
		}
	}
	v.Default = template.CSS(social.WorkshopTheme.Vars())
	for _, e := range []struct {
		key  string
		n    int
		upTo bool
	}{{"coin.exercise_passed", 8, true}, {"coin.quiz_done", 7, true}, {"coin.day_done", social.CoinsDay, false},
		{"coin.badge_earned", social.CoinsBadge, false}, {"coin.streak_milestone", 50, true}, {"coin.course_done", 40, false}} {
		c := strconv.Itoa(e.n)
		if e.upTo {
			c = i18n.T(lang, "coinsUpTo", e.n)
		}
		v.Earn = append(v.Earn, earnLine{Label: i18n.T(lang, e.key), Coins: c})
	}
	s.render(w, r, 200, "shop", Page{Lang: lang, Title: i18n.T(lang, "shopTitle"), Path: "/shop", Class: "me", Data: v})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) apiShopBuy(w http.ResponseWriter, r *http.Request) {
	u := UserOf(r)
	if u == nil {
		http.Error(w, "sign in first", http.StatusUnauthorized)
		return
	}
	var b struct {
		Item string `json:"item"`
		Lang string `json:"lang"`
	}
	if !readJSON(w, r, &b) {
		return
	}
	if !i18n.IsLang(b.Lang) {
		b.Lang = "ka"
	}
	if !attemptLimit.allow("shop:"+u.ID, 30, time.Minute) {
		http.Error(w, "slow down", http.StatusTooManyRequests)
		return
	}
	ctx := r.Context()
	var tz string
	_ = s.DB.QueryRow(ctx, `select tz from users where id = $1`, u.ID).Scan(&tz)
	var out social.Bought
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		var err error
		out, err = social.Buy(ctx, tx, u.ID, b.Item, tz)
		return err
	})
	msg := map[error]string{social.ErrPoor: "shopErrPoor", social.ErrFull: "shopErrFull", social.ErrOwned: "shopErrOwned",
		social.ErrNotNow: "shopErrNotNow", social.ErrUnknown: "shopErrNotNow"}
	for e, key := range msg {
		if errors.Is(err, e) {
			writeJSON(w, http.StatusConflict, map[string]any{"ok": false, "error": i18n.T(b.Lang, key)})
			return
		}
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "balance": out.Balance, "freezes": out.Freezes, "streak": out.Streak,
		"msg": i18n.T(b.Lang, "shopBought", itemName(b.Lang, b.Item))})
}

func (s *Server) apiShopEquip(w http.ResponseWriter, r *http.Request) {
	u := UserOf(r)
	if u == nil {
		http.Error(w, "sign in first", http.StatusUnauthorized)
		return
	}
	var b struct {
		Item string `json:"item"`
	}
	if !readJSON(w, r, &b) {
		return
	}
	if err := social.Equip(r.Context(), s.DB, u.ID, b.Item); err != nil {
		if errors.Is(err, social.ErrNotNow) || errors.Is(err, social.ErrUnknown) {
			http.Error(w, "not yours", http.StatusConflict)
			return
		}
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

// apiCoins feeds the coin popover in the top bar.
func (s *Server) apiCoins(w http.ResponseWriter, r *http.Request) {
	u := UserOf(r)
	if u == nil {
		http.Error(w, "sign in first", http.StatusUnauthorized)
		return
	}
	lang := r.URL.Query().Get("lang")
	if !i18n.IsLang(lang) {
		lang = "ka"
	}
	ctx := r.Context()
	var tz string
	_ = s.DB.QueryRow(ctx, `select tz from users where id = $1`, u.ID).Scan(&tz)
	type line struct {
		Delta int    `json:"delta"`
		Label string `json:"label"`
		When  string `json:"when"`
	}
	var lines []line
	for _, l := range s.ledgerViews(ctx, lang, u.ID, 6) {
		lines = append(lines, line{l.Delta, l.Label, shortDate(lang, l.At)})
	}
	writeJSON(w, 200, map[string]any{"balance": social.LoadWallet(ctx, s.DB, u.ID).Balance, "today": social.EarnedToday(ctx, s.DB, u.ID, tz),
		"lines": lines, "none": i18n.T(lang, "coinNone")})
}
