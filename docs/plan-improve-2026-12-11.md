# Improvement plan, 2026-12-11

Owner's list, plus what a review finds. Go app only (`internal/`, `web/`). Shared groundwork is done:
migration `drizzle/0012_media_ai_tutor.sql` (tables `user_media`, `ai_providers`, `ai_limits`; columns
`users.oauth_avatar`, `users.banner_img`, `ai_calls.user_id|purpose|provider`), `ai.Opts.Purpose` and
`ai.Opts.UserID`, and admin nav links `/admin/ai` and `/admin/tutor`.

## 0. Clean URLs (owner, mid-run; done)
No `/ka` or `/en` in URLs. `internal/web/langpath.go` maps `/x` onto the `/{lang}/x` routes with the
user's language (`users.lang`, else cookie `lang`, else `ka`). Old `/en/...` links save the language and
redirect. The language switch is still `/ka{{.Path}}` and `/en{{.Path}}`. New links never include the lang.
This also fixes owner item 1: `/u/xenycx` now works.

## A. Profiles and media (owner 1, 3)
1. `/u/{handle}` without a language 404s. Only `/en/u/…` and `/ka/u/…` exist. Redirect any lang-less
   learner path that has a lang version (`/u/…`, `/c/…` style links, `/cert/…` if lang-less) to the
   learner's language (cookie, then `ka`).
2. Profile picture upload (png, jpeg, webp, gif; max 2 MB; square crop in the browser is optional).
   Stored in `user_media` (kind `avatar`). On upload set `users.avatar = /media/avatar/{id}?v={unix}` so every
   place that shows `.Avatar` picks it up. "Remove" puts back `users.oauth_avatar`. Login must not overwrite a
   custom avatar (only update `oauth_avatar`, and `avatar` only when it is not a `/media/` URL).
3. Banner upload (kind `banner`, max 3 MB, wide). `users.banner_img` holds its URL. Shown on the public
   profile and the account page header, over the shop banner colour.
4. `/media/{kind}/{userID}` serves the bytes with the stored mime, long cache, `nosniff`.
5. Learners list (`/people` if it exists) and profile cards show avatars.

## B. AI providers (owner 5)
1. `/admin/ai`: a list of providers. The env one ("DeepSeek, from env") is always there and can't be
   deleted. Add a provider: name, kind (`openai` compatible or `anthropic`), base URL, model, API key
   (write only, shown masked as `sk-…abcd`), prices per 1M tokens.
2. Two picks saved in `settings`: which provider writes courses (`writer`), which answers learners (`tutor`).
   A "Test" button sends a tiny JSON prompt and shows the reply and time.
3. `llm.go` routes by `Opts.Purpose`. Anthropic: Messages API (`/v1/messages`, `x-api-key`,
   `anthropic-version: 2023-06-01`), system prompt separate, JSON asked for in the prompt, fences stripped.
   Record provider, purpose and user id in `ai_calls`.

## C. Use the whole page (owner 6)
1. Admin: `.adm` stretches its grid rows, so headings float in the middle of empty space
   (Certificates, Learners). Fix with `align-content: start`; widen to about 1600 px.
2. Admin course list: a responsive grid of course cards (2 to 4 columns), not one long list.
3. Every learner page: check widths at 1440 and 1920. Catalog, course page, profile, shop, boards, people,
   placement use more width with columns where content allows. Reading text stays near 70ch.
4. Check 375 px too: nothing overflows.

## D. AI helper for learners (owner 8)
1. Select text in a Learn step or on a course page, an "Ask" button appears; the answer shows in a side
   panel. Not on Practice or Quiz steps (the button hides while those steps are open).
2. `POST /api/tutor`: needs sign-in. Context: course, day, the selected text, the learner's question.
   Answers in the page language, plain and short, uses `Purpose: "tutor"`, `UserID`.
3. Limits in tokens per 5 h, per day, per week. Defaults in `settings` (`tutor_limits`), per learner
   overrides and a block switch in `ai_limits`. When over, a friendly message with the time it frees up.
4. Admin `/admin/tutor`: turn on or off, defaults, usage per learner (24 h, 7 d), recent questions.
   Per learner limits also on `/admin/users/{id}`.

## E. Subjects, certificates, placement (owner 7, 2, 4)
1. New subject: one prompt ("What should learners learn? For example math"). The AI drafts id, titles,
   taglines, summaries in both languages, accent, glyph, scope, foundation, and what practice it needs.
   Then a short review screen; all the raw fields go under "More settings". Practice: the Linux lab can run
   any tool in the image (python3, sqlite3, git, bc...), so the AI says which tools it would use and warns
   when the subject needs a tool the lab does not have.
2. Certificates: explain on `/admin/certs` how they are made (automatic when a learner finishes every day
   and exercise of a course; path certificate when a whole subject path is done). Add "Issue certificate"
   (pick learner and course) for manual cases, and list issued ones with revoke.
3. Placement test: show on the admin course page and a small admin panel whether each published course
   has a placement bank, with "Write bank". Answer the owner: the bank is AI written per course and the
   test walks the path.

## F. From the review (filled in by the reviewer agent)

1. [C] The top bar has no site nav. Placement, Badges, People, Boards and Shop are only reachable from the `/me` aside
   and the signed-in `me-side` rail, so guests never see them. `web/templates/base.html` 24 to 76. Add a short nav
   in the bar (Courses, Placement, Badges, People, Boards; a menu on mobile) and add Badges, Notifications and
   "My public profile" to the account menu.
2. [C] English pages can't be indexed or shared. With clean URLs the language comes from a cookie and `/en/...`
   redirects to the bare URL (`internal/web/langpath.go` 45 to 62), so crawlers and link previews always get
   Georgian. Accept `?lang=en` (or serve `/en/...` without redirect when there is no cookie), and add
   `<link rel="alternate" hreflang>` in `base.html`.
3. [C] Old links with the language still left: the `me-side` rail (`web/templates/partials/social.html` 224 to 235)
   and `web/templates/shop.html` 17 use `/{{$l}}/...`. Every click costs a redirect and an `update users set lang`
   (`langpath.go` 51 to 54). Drop the prefix.
4. [A] Badge share cards use an SVG `og:image` (`internal/web/social_pages.go` 517); Facebook, X and LinkedIn
   don't show SVG. Add a `badge` kind to `ogImage` in `internal/web/og.go`. Also no share image passes `?lang`, so
   Georgian shares get English cards (`og.go` 25 to 28, `profile.go` 992, `social_pages.go` 705).
5. [C] Home, subject, course and day pages set no `Meta`, so a shared course link has no title, text or image
   (only profile, badge and cert do). Add `ogMeta` in `internal/web/pages.go` (course title and summary, generic
   site PNG).
6. [E] Subject ids `ka` and `en` are not reserved (`internal/learn/subjects.go` 123 to 126), and `langPath` would
   swallow them. Since E1 lets the AI draft the id, add `ka`, `en`, `media`, `badge`, `tutor`, `robots.txt`
   style words to `reservedSubjects`.
7. [A] Review workbook is half hidden and partly English. `web/templates/me.html` 46 prints the raw status
   (`queued`, `generating`, `ready`, `failed`) on Georgian pages, a failed one has no retry, and the button is just
   disabled with no reason when `CanRequestReview` is false (`internal/web/learner.go` 70). Add i18n status words,
   a reason line and retry; also offer it on the day finish card when weak concepts exist.
8. [A] Course badges made in the admin badge editor (`POST /admin/courses/{id}/badge`) never show on the course
   page: `web/templates/course.html` has no badge strip. Show "Badges in this course" there and on the day finish
   card.
9. [A] `/admin/users/{id}` (`web/templates/admin/user.html`) has no per course progress, placement passes or
   review workbooks, and flags show raw `course/day` ids plus raw JSON (line 36). Add a course progress table
   with links and show course titles in flags.
10. [A] `/admin/social` "N open flags" links to `/admin/users`, which can't filter by flags
    (`web/templates/admin/social.html` 7, `admin/users.html`). Add `?flags=1` and link it.
11. [C] No footer on any page (`base.html`): no about or "how the lab works" (browser needs), no privacy note,
    no source link. Add a slim footer; link `/me/export` from the privacy note.
12. [A] `/i/{handle}` only sets a cookie and redirects home (`internal/web/social_pages.go` 959 to 966). The
    visitor sees nothing. Show a small "@x invited you" banner with a Start or Sign in button on the home page.
13. [A] Empty states with no next step: `people.html` 17 "No public profiles yet" and `notifications.html` 6
    "Nothing new". For a signed-in private learner add "Make your profile public" (`/me/settings#privacy`); for
    notifications link to People or the next lesson.
14. [owner] Only GitHub sign-in is on prod (`/en/login`). Learners of non tech subjects may have no GitHub. Set the
    Google OAuth keys in RivetPanel (`login.html` already shows Google when set).
15. [C] `rootRedirect` in `internal/web/server.go` 101 to 116 redirects `/` to `/`. It is unreachable now
    (`langPath` maps `/` first), but it would loop if routing changes. Delete it.
