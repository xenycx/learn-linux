# Plan: learner profiles and the social side

Status: plan only, nothing built yet. Written 2026-12-05. Owner decisions are in section 27.
Applies to the Go server (`cmd/learnlinux`, `internal/*`, `web/`). The SvelteKit app is only the fallback and gets none of this.

---

## 0. Why we do this

Today a learner signs in, does lessons, and the profile page (`/me`) shows a course list, a crew roster (kept in the browser only), known and weak concepts, and review workbooks. Nothing is public, nothing is shared, and nothing pulls a learner back tomorrow.

The goal: make progress **visible, earned, shareable and a reason to come back**, without turning the site into a game that cheapens the learning.

What success looks like:
- A learner opens the site and sees at a glance: their streak, what they did this week, what is next, and what they are close to earning.
- A learner can send one link (profile or certificate) to a friend or an employer, and that link looks great and proves something real.
- A learner who missed a day feels pulled back, not punished.
- People who learn together can see each other's progress and help each other.

---

## 1. Principles (keep to these in every phase)

1. **Earned in the real machine.** Badges and certificates come from checked work in the lab. Reading a page earns nothing big. Every badge says what it proves.
2. **Honest numbers.** Show what really happened. No fake counts, no inflated "top 1%" claims, no invented learners.
3. **Private by default, proud by choice.** A new profile is private. The learner turns on public parts one by one. Nothing about a learner shows to others unless they chose it.
4. **Kind streaks.** Streaks reward showing up, never shame. Freezes and a weekly goal option protect people with jobs and families.
5. **The terminal is the lesson.** Social features must never get between the learner and the lab. No popups during practice. Celebrations happen after the work, quickly.
6. **Two equal languages.** Every string, badge name, badge text, certificate and share card exists in Georgian (informal "შენ") and English. Commands stay in English.
7. **Plain, short words. No em dashes or en dashes.** Also in badge texts, certificate texts and share cards.
8. **Cheap on the server.** 2 GiB, 1 CPU. Counters are updated when events happen, not recomputed on every page view. Images for sharing are made once and cached.
9. **Crew is the visual language.** The command characters (faces, family colours, years) are what makes this site look like itself. Badges, profile art and share cards use the crew, not generic medals and trophies.

---

## 2. What exists today (building blocks)

| Thing | Where | Useful for |
|---|---|---|
| `users` (id, email, name, username, avatar, role, lang, created_at) | db | profile base; `username` is also the lab user name |
| `progress` (user, day, status, completed_at) | db | days done, dates for streaks and heatmap |
| `exercise_attempts` (user, key, passed, attempts, hints_used, last_at) | db | exercises passed, first try, no hints |
| `user_concepts` (strength 0 to 5) | db | skill map, "mastered" badges |
| `course_passes` (placement) | db | "tested out" marks |
| `review_workbooks` | db | review badges |
| Crew catalog (families, colours, years, one line bios) | `internal/crew` | badge art, collection, profile visuals |
| Crew "met" list | browser `localStorage` (`ll-crew-v1`) | must move to the server |
| Certificate page | `/{lang}/c/{slug}/certificate` | signed-in only, no ID, can't be checked by others |
| Quiz answers | not saved | must be saved for quiz badges |

Gaps we must close first: quiz results are not stored, met crew lives only in the browser, there is no event log, no time zone per user, no public handle rules, no settings.

---

## 3. The backbone: one activity log

Everything (streaks, badges, feed, heatmap, stats, notifications) reads from one table of events. Write once, use everywhere.

### 3.1 Table `activity`

| Column | Type | Note |
|---|---|---|
| id | bigserial | |
| user_id | text, fk users, cascade | |
| kind | text | see list below |
| at | timestamptz | server time |
| day_local | date | the learner's local date when it happened (for streaks) |
| course_id | int null | |
| day_id | int null | |
| ref | text null | exercise key, badge id, certificate id, crew name |
| data | jsonb | small details (score, tries, hints) |
| public | boolean | false by default; set from privacy settings at write time and re-applied when settings change |

Indexes: `(user_id, at desc)`, `(user_id, day_local)`, `(kind, at desc)` for global feeds, partial index on `public`.

### 3.2 Event kinds

| kind | When | data |
|---|---|---|
| `exercise_passed` | first time an exercise check passes | tries, hints, challenge yes/no |
| `exercise_failed` | a check fails (not shown in feeds; used for stats) | |
| `quiz_done` | quiz finished | score, total |
| `day_done` | day marked finished | |
| `course_done` | last day of a course done | |
| `course_tested_out` | placement passed a course | score |
| `placement_done` | placement test finished | where they start |
| `badge_earned` | badge given | badge id, tier |
| `cert_issued` | certificate made | cert id |
| `crew_met` | first time a command character is met | crew name |
| `review_done` | personal review workbook finished | |
| `streak_milestone` | streak hits 7, 30, 100, 365 | length |
| `streak_frozen` | a freeze saved the streak | |
| `followed` | learner follows someone (only shown to the person followed) | |
| `kudos_given` | a kudos | to whom, for which event |
| `joined` | sign-up | |

### 3.3 Writing events

- One Go package, `internal/social`, with `Record(ctx, tx, userID, Event)`. Called inside the same transaction as the thing that happened (`/api/attempt`, `/api/progress`, `/api/placement`, quiz save, certificate issue).
- After writing, it calls the badge engine (section 6) and the streak updater (section 5) in the same transaction. Cheap: each checks only rules that care about this event kind.
- Guests: events are not written. When a guest signs in, `/api/merge` replays the guest's local progress as events with their real times where known (from local storage time stamps), marked `data.merged = true`. Merged events count for badges and the heatmap, but merged days before sign-up do not build a streak (no way to prove them). Clear rule, shown in the UI: "Your streak starts the day you sign in."

### 3.4 Daily rollup

Table `activity_days` (user_id, day_local, exercises, days_done, quizzes, minutes_est, points). One row per learner per active day. Updated in the same transaction as each event (upsert, `+1`). The heatmap, streaks and weekly stats read this small table, never the raw log.

### 3.5 Backfill

A one-time job `backfill_activity` builds events from `progress.completed_at`, `exercise_attempts.last_at` (passed ones), `course_passes.created_at`. Times may be rough for exercises (last_at is the last try, not the pass), which is fine. Streaks are rebuilt from the backfilled days. Badges are then awarded silently (no popups for old work, one summary toast on next visit: "You earned 6 badges for work you already did.").

---

## 4. Profiles

### 4.1 Two views of one profile

- **Own profile** `/{lang}/me`: everything, plus settings and private stats. Replaces today's `/me` (keeps all current parts: courses, roster, concepts, review, placement).
- **Public profile** `/{lang}/u/{handle}`: only what the learner chose to show. 404 (not 403) for private profiles, so the handle does not leak.

### 4.2 Handle

- New column `users.handle` (unique, lowercase, 3 to 24 chars, `a-z 0-9 _ -`, starts with a letter). Default from `username` (GitHub login) if free, else from the name, else `learner-<n>`.
- Changeable once every 30 days. Old handle redirects for 90 days (table `handle_history`).
- Reserved list: admin, api, auth, en, ka, u, c, me, placement, review, root, user, tester, support, help, and Linux system names (root, bin, daemon, nobody, etc).
- The lab user name stays as it is today (`username`), so changing the handle never breaks the learner's lab files.

### 4.3 Profile fields

| Field | Default | Notes |
|---|---|---|
| Display name | from OAuth | 1 to 40 chars |
| Handle | see above | |
| Avatar | OAuth avatar | option: use a crew face as avatar instead (their favourite command) |
| Bio | empty | 160 chars, plain text, no links in v1 (spam) |
| Location | empty | free text, 40 chars, optional |
| Goal | empty | pick one: "first job in IT", "RHCSA exam", "studies", "for fun", "work skills", or own text |
| Favourite command | empty | picks a crew member; shown big on the profile |
| Links | none | GitHub (from OAuth, toggle), personal site (later, after spam rules) |
| Language | `users.lang` | |
| Time zone | from the browser | `Intl.DateTimeFormat().resolvedOptions().timeZone`, saved on first visit, editable; default `Asia/Tbilisi` |
| Joined | created_at | shown as month and year |

### 4.4 Privacy settings

Table `user_settings` (user_id pk, jsonb with typed Go struct, updated_at). Each part can be off, "people I follow back" (friends), or public.

| Part | Default |
|---|---|
| Profile page exists publicly | off |
| Show courses done and in progress | public, once profile is on |
| Show badges | public, once profile is on |
| Show certificates | public, once profile is on |
| Show heatmap and streak | public, once profile is on |
| Show activity feed | friends |
| Show skill map | off |
| Appear in leaderboards | off (opt in) |
| Allow follows | on |
| Allow kudos | on |
| Show GitHub link | off |

Rules:
- Changing a setting re-marks past `activity.public` rows (one UPDATE, background job if large).
- A "Preview as others see it" button on `/me`.
- Admins see everything in admin only, never through the public page.

### 4.5 Public profile layout (desktop; phone stacks the same order)

1. **Header card, styled as a terminal login:**
   ```
   Last login: Thu Dec  5 18:02 from learn.xenyc.ge
   [nino@rocky9 ~]$ whoami
   nino  ·  Nino Beridze  ·  Tbilisi  ·  joined 2026-11
   ```
   Avatar (or favourite crew face, large), display name, handle, bio, goal tag, follow button, share button.
2. **Stat strip:** current streak (with flame drawn as a tiny ASCII-style crew mark, not an emoji), longest streak, days done, exercises passed, courses done, crew met (n / total).
3. **Path map:** the learning path as a line of stations (like the catalog path): done stations lit in family colours, current station pulsing gently, upcoming dim. Tested-out courses show a different mark. Clicking a station opens the course.
4. **Heatmap:** 53 weeks by 7 days, cells coloured by activity points. Hover shows "3 exercises, 1 day done, 12 Dec". Month labels. Toggle "this year / last 12 months".
5. **Badge case:** pinned badges first (the learner picks up to 6), then the rest by rarity. "12 of 64".
6. **Certificates:** cards with course name, date, ID, "Verify" link.
7. **Crew wall:** the roster with met members lit, grouped by family, with counts per family. This is the "collection".
8. **Recent activity:** last 20 public events, grouped by day.
9. **Skill map (if shown):** concept families as a radar or a bar list, from `user_concepts.strength`.

### 4.6 Own profile extras (`/me`)

- Everything above, plus private stats:
  - time spent (estimate from activity gaps, labelled "about"), first try pass rate, hints used per exercise, quiz average, most failed concept, best hour of the day.
  - "Close to earning": the 3 badges with the most progress, with bars ("8 of 10 exercises without hints").
  - Streak panel with freezes left, weekly goal setting.
- Settings tab: profile fields, privacy, notifications, handle, time zone, data export, delete account.
- Review workbooks and weak concepts stay here (private only).

### 4.7 Profile data export and delete

- Export: JSON of profile, settings, activity, attempts, badges, certificates. Made on request, streamed, no job needed (small data).
- Delete: confirm by typing the handle. Cascades all rows. Certificates are revoked (verify page then says "This certificate was removed by its owner"). Public handle released after 90 days.

---

## 5. Streaks

### 5.1 What counts as an active day

A day (in the learner's own time zone) counts if they did at least one of:
- passed an exercise (new or review);
- finished a quiz;
- finished a day.

Reading alone does not count (principle 1). A concept day with no lab work: finishing its quiz counts.

### 5.2 Data

Table `streaks` (user_id pk):

| Column | Note |
|---|---|
| current | days |
| longest | days |
| last_day | the learner's local date of the last active day |
| freezes | 0 to 2 |
| freezes_used | total ever, for stats |
| goal_kind | `daily` or `weekly` |
| weekly_target | 3 to 7 days, when weekly |
| week_current | weeks in a row the weekly goal was met |
| week_longest | |
| updated_at | |

### 5.3 Rules

- On an active day event: if `last_day` is today, nothing. If yesterday, `current + 1`. If older and a freeze can cover each missed day, use freezes (one per missed day, max 2), log `streak_frozen`, then `+1`. Else `current = 1`.
- Streaks are checked lazily: when the learner next shows up (or when the profile is rendered, the displayed streak is "current if last_day >= yesterday, else 0", without writing).
- **Freezes:** earned, not bought. One freeze for every 7 day streak milestone, max 2 held. Shown as small ice cubes near the streak.
- **Weekly goal mode:** for people who can't do every day. "3 days a week" streak counts weeks. Both numbers shown; the learner picks which one is big on the profile.
- **Repair (once a month):** if a streak of 7+ broke, the next day a card offers "Do 2 exercises today to repair your streak." Doing it restores the streak. Only one repair per 30 days.
- **Time zone changes:** saved with an effective date; a change can't create two "todays". Limit time zone changes to once per 24 h.
- **Milestones:** 3, 7, 14, 30, 50, 100, 200, 365, then every 365. Each writes `streak_milestone` and can award a badge.

### 5.4 Streak visuals

- **Top bar:** small streak counter next to the profile link: a crew mark plus number. Grey if today is not done yet, amber when done. Tooltip: "Do one exercise today to keep your 12 day streak."
- **After the first active event of the day:** a small toast in the corner, not a modal: "Day 13. Streak kept." with the number ticking up. Respect reduced motion.
- **Profile:** big number, longest, freezes, last 14 days as a row of dots.
- **Evening nudge (optional, later):** see notifications.

---

## 6. Badges

### 6.1 Rules for badges

- Every badge has: id, family (crew family colour or "special"), tier (none, or bronze, silver, gold drawn as 1, 2, 3 rings), name and text in both languages, criteria in code, "how to earn" hint, rarity (share of active learners who have it, computed nightly).
- Badges are **never taken away**, except by an admin for cheating.
- Only serious badges: each one proves skill or steady work (owner decision). No joke, time of day or secret badges.
- Badge text is short and plain. Example: name "No Hints Needed", text "Passed 10 exercises without opening a hint."

### 6.2 Data

- `badges` defined in Go code (`internal/social/badges.go`), not in the db: id, tier thresholds, kinds of events it listens to, check function. Texts in `internal/i18n/strings.json` under `badge.<id>.name` and `badge.<id>.text`.
- Table `user_badges` (user_id, badge_id, tier, earned_at, event_id, pinned bool, pk user+badge). Tier upgrades update the row and write a new `badge_earned` event.
- Table `badge_stats` (badge_id, tier, holders, rarity) refreshed nightly.
- Progress for "close to earning": each badge check function returns `(have, need)`; the own profile calls these for the top candidates (cached per user for 5 minutes).

### 6.3 Badge catalog (first set, about 45)

**Getting started**
| id | Name | Earn |
|---|---|---|
| first-login | Hello, Rocky | Sign in and open the lab once. |
| first-command | First Command | Pass your first exercise. |
| first-day | Day One | Finish your first day. |
| first-quiz | Quiz Taker | Finish a quiz. |
| placement | Know Where You Stand | Finish the placement test. |
| profile-set | Name on the Door | Fill in bio, goal and favourite command. |

**Progress (tiers)**
| id | Name | Bronze / Silver / Gold |
|---|---|---|
| exercises | Hands on Keys | 10 / 100 / 500 exercises passed |
| days | Day by Day | 5 / 30 / 100 days done |
| courses | Course Collector | 1 / 5 / 15 courses done |
| challenges | Up for It | 1 / 10 / 40 challenge exercises |
| quizzes | Sharp Mind | 5 / 30 / 100 quizzes with full score |

**Skill and care**
| id | Name | Earn |
|---|---|---|
| no-hints | No Hints Needed | 10 / 50 / 200 exercises without hints |
| first-try | Clean Run | 10 / 50 / 200 exercises passed on the first check |
| perfect-day | Perfect Day | A day with every exercise first try, no hints, and a full quiz |
| comeback | Never Give Up | Pass an exercise after 5 or more failed checks |
| reviewer | Back to Basics | Finish a review workbook |
| mastery-<family> | Master of <family> | Every concept in a crew family at strength 4 or more (7 badges, one per family) |

**Streaks**
| id | Name | Earn |
|---|---|---|
| streak | On a Roll | 7 / 30 / 100 day streak |
| streak-365 | A Year at the Prompt | 365 day streak (special art) |
| week-goal | Steady Hands | 4 / 12 / 52 weeks in a row with the weekly goal |
| frozen | Saved by the Ice | Have a freeze save your streak |
| repaired | Back on Track | Repair a broken streak |

**Crew (collection)**
| id | Name | Earn |
|---|---|---|
| crew-<family> | <family> Crew | Meet every member of a family (7 badges) |
| crew-all | Full Crew | Meet every crew member |
| crew-old | Old Timers | Meet 10 commands older than 1980 |
| crew-50 | Crowd | Meet 50 crew members |

**Course specific (made by the AI with the course, see 6.4)**
| id | Name | Earn |
|---|---|---|
| course-<slug> | e.g. "Permission Granted" for a permissions course | Finish the course |

**Social**
| id | Name | Earn |
|---|---|---|
| first-follow | Not Alone | Follow someone |
| kudos-give | Cheerleader | Give 10 / 50 kudos |
| kudos-get | Well Liked | Get 10 / 100 kudos |
| helper | Helper | 5 / 25 answers marked helpful (phase 6, only if help threads are built) |
| invite | Bring a Friend | A friend you invited finishes their first day |

### 6.4 AI-written course badges

- When a course is planned, the planner prompt also returns a badge: name (both languages), one line text, and the crew member it features. Saved in a new `courses.badge` jsonb.
- Same STYLE rules (plain, short, no dashes; `plain()` applies).
- Admin can edit it on the course page.
- Course badges show the featured crew face inside a ring of the course's family colour.

### 6.5 Badge visuals

- Each badge is an SVG made in Go at request time and cached (hash of id + tier). Layout: a rounded square "keycap" (like a keyboard key, which fits the terminal theme), the family colour as the rim, a crew face or a small mono glyph in the middle, tier rings as 1, 2 or 3 thin lines on the keycap edge.
- Locked badges: dark keycap, outline only, with the "how to earn" text.
- Earn moment: the keycap "presses down" (a 200 ms spring), the rim lights in the family colour, then a short line of text. In a corner toast, not a modal, and never during a check result the learner is reading. If several badges come at once, show one toast "3 new badges" that opens the badge case.
- Badge page `/{lang}/badges`: all badges, filters (earned, close, locked), rarity shown as "12% of learners".
- Badge detail `/{lang}/badges/{id}`: big keycap, text, how to earn, rarity, date earned, and "Recently earned by" (public profiles only, up to 12 faces).

---

## 7. Certificates

### 7.1 Kinds

| Kind | When |
|---|---|
| Course certificate | All days of a course done (as today). |
| Tested-out record | Placement passed a course. Not a certificate; shows as "Tested out" on the profile, with score. Honest. |
| Path milestone | Groups of courses done, for example "Linux Basics" (all beginner courses), "Linux Admin Foundations" (the RHCSA range). Defined in code as lists of course tags, or by admin in `/admin`. |
| Streak certificate | Optional, fun: 100 and 365 day streak. Clearly not a skill claim. |

### 7.2 Data

Table `certificates`:

| Column | Note |
|---|---|
| id | short public code, 10 chars, Crockford base32 (no 0/O/1/I confusion), e.g. `LW-7KQ3-M9TX` |
| user_id | |
| kind | course, path, streak |
| course_id / path_id | |
| title_snapshot | jsonb both languages, frozen at issue time |
| name_snapshot | the name on the certificate, frozen (learner can re-issue with a new name once) |
| days, exercises, hours_est | frozen numbers for the certificate text |
| score | quiz average and first try rate, frozen |
| issued_at | |
| revoked_at, revoke_reason | |
| sig | HMAC-SHA256 over the frozen fields with a server secret (`CERT_SECRET` env var, the owner sets it) |

### 7.3 Pages

- `/{lang}/cert/{id}`: **public verify page**, no sign-in needed. Shows the certificate, "Verified: issued by Linux Workshop on 2026-12-05 to Nino Beridze", the course outline (day titles), what was checked ("23 exercises checked in a real Rocky Linux 9"), and a link to the public profile if public. If revoked, a clear red line.
- The current `/c/{slug}/certificate` becomes "issue if needed, then redirect to `/cert/{id}`".
- **Print:** A4 landscape print CSS (exists, improve). **PDF:** made in the browser with print to PDF; no server PDF library needed.
- **Image:** `/cert/{id}.png` (1200x630) for sharing and LinkedIn, drawn by Go (see 11.3).
- **LinkedIn:** an "Add to profile" button using LinkedIn's public add-certification URL (name, organisation, issue month and year, cert ID, cert URL). No API key needed.
- **QR code** on the printed certificate pointing to the verify page (small Go QR lib, pure Go).

### 7.4 Certificate design

- Dark by default (screen), with a light print version.
- Top: the course's crew lineup as a row of faces (as today).
- Middle: the learner's name large, the course title, the date.
- A terminal block as the "seal":
  ```
  [nino@rocky9 ~]$ verify LW-7KQ3-M9TX
  OK  23 exercises checked  ·  5 days  ·  issued 2026-12-05
  ```
- Bottom: verify URL, QR, and the issuer: "Linux Workshop, learn.xenyc.ge" (en) or "Linux-ის სახელოსნო, learn.xenyc.ge" (ka).
- Both languages: the certificate is issued in the learner's language with a toggle on the verify page to view the other.

### 7.5 Trust rules

- A certificate is only issued if every day of the course has `progress.completed` and every non-concept day has all exercises passed (stricter than today, which checks days only). If a course grew new days after issue, the certificate stays valid (frozen snapshot).
- Admin can revoke with a reason (`/admin/users/{id}`).
- Anti-cheat signals (section 13) can hold an issue for admin review instead of auto-issuing.

---

## 8. Activity and feeds

### 8.1 Own activity

On `/me`: a timeline grouped by local day: "Today: passed 4 exercises in Copying Files, finished day 3, earned No Hints Needed (bronze)." Filter by kind. Infinite scroll with keyset paging on `(at, id)`.

### 8.2 Following feed

- `/{lang}/feed` for signed-in learners: public (or friend-visible) events of people they follow, newest first, grouped ("Nino passed 6 exercises today").
- Only "big" kinds in feeds: day_done, course_done, badge_earned (not every bronze; silver and up, plus special), cert_issued, streak_milestone, crew family completed. Exercise passes are summarized per day, never listed one by one.
- Each item can get a **kudos** (a single tap, shown as a small "terminal bell" icon `\a` with a count). No comments on feed items in v1 (moderation cost).

### 8.3 Global "live" strip

On the home page, a quiet line that shows real recent public events: "Someone in Tbilisi just finished Shell Basics." Only public profiles, names shown only if the profile is public, otherwise "a learner". Only shown when there are real events in the last 24 h. Never invented (principle 2).

### 8.4 Course page social layer

- "Learners on this course": count of people who started, finished (real numbers).
- Faces of up to 12 public profiles who finished it recently.
- Per day: "84% of learners pass exercise 3 on the first try" style hints (only when 20+ learners did it, to avoid noise and privacy issues).

---

## 9. Following, friends, kudos

### 9.1 Follow model

- Table `follows` (follower_id, followee_id, created_at, pk both). One way, like GitHub.
- "Friends" = follow each other. Used by privacy level "friends".
- Block: table `blocks` (blocker, blocked). A block removes follows both ways and hides each from the other everywhere.
- Limits: 500 follows per learner, 50 new follows per day (anti spam).

### 9.2 Finding people

- Search by handle or name (public profiles only), `/{lang}/people?q=`.
- "People on your path": public learners on the same course as you this week.
- Invite link: `/{lang}/i/{handle}` sets a cookie; when the new learner signs up, both follow each other (if both allow) and the inviter can earn "Bring a Friend".

### 9.3 Kudos

- Table `kudos` (from_user, activity_id, created_at, pk both). One per event per person.
- Count stored on `activity.data.kudos` or a small counter table for speed.
- Shown to the receiver in notifications: "Giorgi sent kudos for your 30 day streak."

---

## 10. Leaderboards (opt in only)

- Off for everyone by default. A learner turns it on in privacy.
- Boards:
  - **This week:** points from the weekly rollup (see 10.1). Resets Monday 00:00 Tbilisi time.
  - **Friends this week:** same, only people you follow who also opted in.
  - **Per course this month:** who finished it, by date (a "finishers wall" more than a race).
- No all-time board (it only rewards early users and discourages new ones).
- Show top 50 and "you are #132". Ties share a rank.

### 10.1 Points (used only for boards and the heatmap colour)

| Action | Points |
|---|---|
| Exercise passed | 10 |
| First try bonus | +5 |
| No hints bonus | +3 |
| Challenge exercise | +10 |
| Quiz finished | 5 + 2 per right answer |
| Day done | 20 |
| Course done | 100 |
| Review workbook exercise | 6 |

Points are not shown as a big "XP" number on profiles (we avoid the game feel). They only drive the heatmap and weekly boards. Re-passing an already passed exercise gives 0.

---

## 11. Visuals (the look of all of this)

Keep to DESIGN.md (dark, terminal, workshop; family colours; crew faces). New visual pieces:

### 11.1 Components

| Component | Description |
|---|---|
| `streak-chip` | Top bar: tiny crew mark + number; grey before today's work, accent after. |
| `heatmap` | SVG grid, 5 levels using the accent at rising strength; empty cells `--rule`. Rounded 2px cells. Keyboard: arrow keys move a focus cell, which reads out the day. |
| `keycap-badge` | Badge as a keyboard key (6.5). Sizes 32, 64, 128. |
| `path-map` | Horizontal stations (desktop), vertical (phone). Reuses the catalog path look. |
| `crew-wall` | Roster grid with lit and dim faces (exists, moves to server data). |
| `stat-strip` | Mono numbers with small labels, like `uptime` output. |
| `terminal-card` | Header styled as a login banner (4.5). |
| `toast-celebrate` | Corner toast with a keycap press animation; stacks; auto hides after 4 s; pauses on hover. |
| `skill-bars` | Concept strength per family as horizontal bars in family colours. |
| `share-sheet` | Small menu: copy link, download image, LinkedIn, X, Facebook (plain links, no SDKs, no trackers). |

### 11.2 Motion

- Only after work is done (pass, finish, earn). Never during reading or typing.
- Max 400 ms. Springs from DESIGN.md tokens.
- `prefers-reduced-motion`: no movement, only a colour change and text.
- No confetti. The "celebration" is the crew: the faces of the commands just used hop once (exists on the day page) and the badge keycap presses.

### 11.3 Share images (Open Graph)

- `/og/u/{handle}.png`, `/og/cert/{id}.png`, `/og/badge/{handle}/{badge}.png`, `/og/course/{slug}.png`.
- Made in Go with an SVG template rendered to PNG. Options, pick one in phase 1:
  1. `github.com/srwiley/oksvg` + `rasterx` (pure Go, limited SVG; fine for our simple shapes and text if fonts are embedded as paths), or
  2. draw directly with `golang.org/x/image/font` + `image/draw` (simplest, full control, Noto Sans and Noto Sans Georgian TTF embedded).
  Recommendation: option 2. Georgian text must render correctly, so the Georgian font is embedded.
- Cached on disk in `.cache/og/` keyed by content hash; regenerated when data changes. Served with `Cache-Control: public, max-age=86400`.
- Private profiles get a generic site image (no data leak).
- Meta tags on profile, cert, badge, course pages: `og:title`, `og:description`, `og:image`, `twitter:card=summary_large_image`.

### 11.4 Year in review (later)

Every December, a "Your year at the prompt" page: total days, longest streak, top crew members met, first and latest certificate, hardest exercise passed (most tries). Shareable image. Only from real data.

---

## 12. Notifications

### 12.1 In-site (v1)

- Table `notifications` (id, user_id, kind, data, read_at, created_at). Kept 90 days.
- Bell in the top bar with an unread count. Kinds: new follower, kudos, badge earned (when earned in a background job, e.g. backfill), certificate ready, streak at risk (shown on first visit after 18:00 local if today is not done), review workbook ready.
- Mark all read. Settings per kind.

### 12.2 Outside the site: not now

- No email and no browser push for now (owner decision). Everything lives in the in-site bell.
- If this changes later: a weekly digest and a "streak at risk" note, both opt in, through a provider the owner picks and sets the keys for.

---

## 13. Fairness and anti-cheat

The checks run in the learner's browser, so a determined person can fake a pass. We accept some of that, but protect what matters (certificates, boards).

- **Rate limits:** `/api/attempt` max 1 pass per exercise per 3 seconds; max 300 attempts per hour per user.
- **Plausibility:** a day finished faster than (exercises x 20 s) is flagged; flagged days count for progress but not for boards or auto-issued certificates. Admin sees flags.
- **Check tokens (later):** the server gives each exercise a one-time nonce on page load; the check script prints a hash of nonce + exercise result; the server verifies it. Raises the bar without a server VM.
- **Certificates:** if a course has flags, the certificate goes to "pending review" and the admin approves in one click. The learner sees "Your certificate is being checked. Usually within a day."
- **Boards:** flagged learners are hidden from boards until reviewed.
- Admin `/admin/users/{id}`: activity, flags, badges, certificates, revoke, reset streak, ban from social (keeps learning).

---

## 14. Moderation and safety

- Free text exists only in: display name, bio, location, and (phase 6, if built) help posts.
- A small word filter list (both languages) for names and bios; matches go to admin review instead of being shown.
- Report button on public profiles and posts: table `reports` (reporter, target kind, target id, reason, status). Admin queue in `/admin/reports`.
- Admin actions: hide bio, reset name, hide profile, ban from social features.
- No direct messages in this plan (too much moderation cost for one owner).
- Kids: the site has no age gate today. Social features are off for everyone until they turn on their public profile, which keeps the default safe.

---

## 15. Study groups: dropped

The owner decided study groups and a teacher view are not needed. No group tables, pages or badges.

## 16. Help between learners (phase 6, optional)

- On each exercise, a "Stuck? See how others thought about it" link opens a small thread (only after 3 failed checks, so it doesn't spoil).
- Posts are hints, not answers: a soft rule shown in the box, plus a filter that hides posts containing the exact check script strings.
- Helpful votes feed the "Helper" badge.
- Needs moderation (section 14). Decide after phases 1 to 4 are live.

---

## 17. Home and course page changes

- **Home, signed in:** a "Today" card at the top: streak state, the next day to do (exists), "close to earning" (1 badge), and 3 feed items from people you follow.
- **Home, signed out:** unchanged, plus the real live strip (8.3) if there are events.
- **Course page:** finishers count and faces (8.4), the course badge preview ("Finish to earn Permission Granted").
- **Day page, after "Finish the day":** a summary card: exercises, first try count, hints used, points this week, streak, new badges. Buttons: next day, share.

---

## 18. Data model summary (new migrations)

Migration `0007_social` (Drizzle schema in `src/lib/server/db/schema.ts`, since the Go migrator reads Drizzle's journal; generate with drizzle-kit as today):

- `users`: add `handle text unique`, `bio text`, `location text`, `goal text`, `fav_command text`, `tz text default 'Asia/Tbilisi'`, `avatar_kind text default 'oauth'`, `handle_changed_at timestamptz`, `social_banned boolean default false`.
- New tables: `user_settings`, `activity`, `activity_days`, `streaks`, `user_badges`, `badge_stats`, `certificates`, `follows`, `blocks`, `kudos`, `notifications`, `handle_history`, `quiz_results`, `crew_met`, `reports`, `flags`.
- Phase 6 (only if help threads are built): `help_posts`, `help_votes`.
- `courses`: add `badge jsonb`.

`quiz_results` (user_id, day_id, score, total, answers jsonb, at). Fixes the "quiz answers are not saved" gap.
`crew_met` (user_id, crew, first_at, day_id). Fixes the "crew lives in localStorage" gap; the browser list is merged in on next sign-in.

---

## 19. Server design (Go)

- Package `internal/social`:
  - `events.go`: `Record`, event kinds, rollup upsert.
  - `streaks.go`: update and display logic, pure functions tested with table tests (time zones, freezes, repair, weekly).
  - `badges.go`: catalog + checks; `Evaluate(ctx, tx, user, event) []Award`.
  - `certs.go`: issue, sign, verify, revoke, code generator.
  - `privacy.go`: settings struct, `Visible(viewer, owner, part) bool` (one function used by every page; unit tested).
  - `follow.go`, `kudos.go`, `notify.go`, `boards.go`.
  - `og.go`: share images.
- Pages in `internal/web/profile.go`, `social.go`, `cert.go`; templates `web/templates/profile.html`, `badges.html`, `cert.html`, `feed.html`, `people.html`; partials for keycap, heatmap, stat strip.
- JS: `web/js/profile.ts` (heatmap focus, share sheet, settings form), `web/js/celebrate.ts` (toasts, used by day page after `/api/attempt` returns awards).
- `/api/attempt` and `/api/progress` responses gain `{awards: [...], streak: {...}}` so the day page can celebrate without another request.
- Nightly job `social_nightly` (in the existing job queue, no AI, cheap): badge rarity, board snapshots, old notification cleanup, streak display cleanup. Runs at 03:00 Tbilisi time via the autopilot tick or its own ticker.
- Caching: public profile HTML per handle cached 60 s (in-memory, invalidated on that user's events); badge SVGs and OG images cached by hash.
- Server cost check: each event adds about 3 to 6 small queries inside one transaction. At current scale this is nothing. Heatmap reads at most 371 rows from `activity_days`.

---

## 20. URLs

| URL | What |
|---|---|
| `/{lang}/me` | Own profile (tabs: Overview, Activity, Badges, Certificates, Settings) |
| `/{lang}/me/settings` | Settings |
| `/{lang}/u/{handle}` | Public profile |
| `/{lang}/u/{handle}/badges` | Their badges |
| `/{lang}/badges` | All badges |
| `/{lang}/badges/{id}` | One badge |
| `/{lang}/cert/{id}` | Verify certificate |
| `/cert/{id}.png`, `/og/...` | Images |
| `/{lang}/feed` | Following feed |
| `/{lang}/people` | Search and suggestions |
| `/{lang}/boards` | Leaderboards |
| `/{lang}/i/{handle}` | Invite link |
| `/{lang}/notifications` | All notifications |
| `POST /api/follow`, `/api/kudos`, `/api/settings`, `/api/quiz`, `/api/crew`, `/api/notifications/read` | JSON APIs, same session and CSRF rules as today |
| `/admin/users`, `/admin/users/{id}`, `/admin/reports`, `/admin/certs` | Admin |

---

## 21. Strings (i18n)

- All new strings in `internal/i18n/strings.json`, both `ka` and `en`. About 220 new keys (45 badges x 2, pages, settings, notifications).
- Badge names in Georgian are written by hand style, not word for word (e.g. "No Hints Needed" -> "მინიშნების გარეშე"). Short, informal "შენ".
- Numbers and dates: Georgian month names in `ka`. Plurals: Georgian does not change nouns after numbers, English needs `plural` (exists in templates).
- A test that fails the build if a key is missing in one language or has an em or en dash.

---

## 22. Accessibility

- Heatmap: a hidden table alternative ("12 Dec: 3 exercises") and keyboard navigation.
- Badges: the keycap SVG has a title; locked state is said in text, not just colour.
- Toasts: `role=status`, `aria-live=polite`; never steal focus.
- All new pages keyboard friendly; focus rings as DESIGN.md.
- Colour: family colours already checked for contrast on dark; tier rings also differ by count, not only colour.

---

## 23. Phases

Each phase ships on its own, is useful alone, and keeps existing courses working.

### Phase 1: foundation (no public parts yet)
- Migration `0007_social`: users columns, settings, activity, activity_days, streaks, quiz_results, crew_met.
- `social.Record` wired into attempt, progress, placement, quiz, crew.
- Save quiz results. Move crew met to the server (merge from localStorage).
- Time zone capture.
- Backfill job.
- Streaks: logic, top bar chip, day-finish summary card.
- Own heatmap and stat strip on `/me`.
- Tests: streak table tests (time zones, freezes), event rollup, backfill on a copy of local data.
**Done when:** a signed-in learner sees their streak and heatmap, and both match their real history.

### Phase 2: badges
- Badge engine, first 40 badges, keycap SVG, toasts on the day page, badge case on `/me`, `/badges` pages, "close to earning".
- Silent backfill awards with one summary toast.
- AI course badges: planner prompt change, admin edit field (keep STYLE and the exercise contract intact).
**Done when:** passing an exercise can award a badge with a toast, and old work shows its badges.

### Phase 3: certificates
- `certificates` table, issue rules, signed codes, `/cert/{id}` verify page, print and QR, LinkedIn link, path milestones, admin revoke.
- Owner sets `CERT_SECRET`.
- Existing finishers: certificates issued on their next visit (or by a one-time job), dated with their real finish date.
**Done when:** a stranger can open a certificate link without signing in and see it is real.

### Phase 4: public profiles and sharing
- Handles, profile fields, privacy settings, public `/u/{handle}`, preview as others see it.
- OG images for profiles, certs, badges, courses.
- Share sheet.
- Course page finishers, home "Today" card.
- Export and delete account.
**Done when:** a learner can turn on a public profile, share it, and the link preview shows their real stats.

### Phase 5: social graph
- Follows, blocks, kudos, feed, notifications (in-site), people search, invite links, opt-in boards, live strip.
- Reports and the admin moderation queue, word filter.
**Done when:** two learners can follow each other, see each other's progress, and send kudos; the admin can handle a report.

### Phase 6: extras (decide after phase 5)
- Help threads with hint-not-answer rules.
- Year in review.

---

## 24. Testing

- Go unit tests: streak rules (every edge: midnight, time zone change, DST in other zones, freeze use, repair, weekly), badge checks (each badge with a tiny fixture), privacy `Visible` matrix, cert sign and verify, handle rules.
- Integration test with a local Postgres: an exercise pass writes activity, rollup, streak, badge in one transaction, and a failure rolls all back.
- Template render tests for each new page in both languages (no missing keys, no dashes).
- Browser check (preview): toasts, heatmap keyboard, share sheet, print view, phone layout.
- Load sanity: 10k fake events for one user; profile render under 30 ms.

## 25. Measuring if it works

Real numbers only, admin view `/admin/social`:
- Day 1, day 7, day 30 return rate of signed-in learners, before and after phase 1.
- Share of learners with a streak of 3+.
- Certificates issued and verify page views.
- Public profiles turned on.
- Follows and kudos per week.
No third party analytics; computed from our own tables.

## 26. Risks

| Risk | What we do |
|---|---|
| Game feel cheapens learning | Points hidden, badges tied to checked work, no confetti, no all-time board. |
| Faked passes | Section 13; certificates can need review. |
| Privacy leak | Private by default, one `Visible` function, 404 for private, tests. |
| Spam and abuse | No links in bios, no DMs, limits, reports, word filter. |
| Server load | Rollups, caches, nightly job, no per-view recomputation. |
| Streak stress | Freezes, weekly mode, repair, no shame copy. |
| Two languages drift | Build test for missing keys. |
| Old courses change after a certificate | Frozen snapshots. |

## 27. Owner decisions (2026-12-05)

1. **Public profiles:** launch with phase 4, after streaks, badges and certificates. Private by default.
2. **Leaderboards:** yes, opt in only, weekly and friends boards. No all-time board.
3. **Study groups and teacher view:** not needed. Dropped from the plan.
4. **Email:** no email and no push for now. In-site notifications only.
5. **Certificate issuer:** "Linux Workshop, learn.xenyc.ge" in English and "Linux-ის სახელოსნო, learn.xenyc.ge" in Georgian.
6. **Badges:** serious only. No fun, time of day or secret badges.
7. **Handles:** the GitHub login by default when it is free; changeable once every 30 days.
