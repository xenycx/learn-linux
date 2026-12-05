# Go rewrite plan

Branch: `go-rewrite`. Production keeps running the SvelteKit app on `main` until the Go app is complete and checked. Nothing here deploys before the cutover step.

## Why
The owner asked for the whole app in Go, with a full UI redesign and much more interactivity (live lessons, a path map, a keyboard layer).

## Shape

```
cmd/learnlinux/        main: serve, migrate, bundle
internal/
  config/              env vars
  db/                  pgx pool, queries, drizzle-compatible migrator
  auth/                sessions (ll_session, sha256), GitHub + Google OAuth, dev login
  i18n/                ka + en strings (port of src/lib/i18n.ts)
  workbook/            types + validation (port of src/lib/workbook.ts), prose merge
  path/                learning path order, unlock rules
  progress/            attempts, day status, placement passes, guest merge
  ai/                  DeepSeek client, prompts, generate, recheck
  jobs/                Postgres queue, one worker
  autopilot/           decide() + tick (tests ported from tests/autopilot.test.mjs)
  lab/                 client for the Node lab helper (verify workbooks)
  web/                 handlers, templates, markdown (goldmark, safe), vm files
web/
  templates/           html/template pages
  css/                 new design system
  js/                  client islands (TypeScript, bundled by esbuild's Go API)
lab/                   Node helper: unkernel checker (labvm.ts + verify.ts), HTTP on 127.0.0.1
drizzle/               unchanged SQL migrations (the Go migrator reads the drizzle journal)
```

## Key decisions
- **One day = one page.** Learn, Practice and Quiz live in one document and switch on the client (View Transitions, URL kept in sync). The lab VM stays alive across steps, as it does today.
- **Checker stays in Node.** Go starts `node lab/server.mjs` as a child process and restarts it if it dies. One VM user at a time, snapshot restore, worker threads (same as `labvm.ts`).
- **Markdown renders on the server** with goldmark, raw HTML off and unsafe links removed (fixes today's `javascript:` link gap).
- **Same database.** No schema change. The Go migrator reads `drizzle/meta/_journal.json` and the `drizzle.__drizzle_migrations` table, so production does not re-run old migrations.
- **Same URLs** for learners (`/ka/...`, `/en/...`), so links and bookmarks keep working. Old `?/action` form endpoints become plain POST routes.
- **Admin checked on every request** (today form actions under `/admin` skip the check). CSRF: Origin check on every POST.
- **Client JS:** small TypeScript modules, no framework: lab + terminal (xterm), exercise checker, quiz, placement, command palette, path map, admin editor. Bundled with esbuild's Go API from `node_modules` (xterm, unkernel/web, fonts).

## Phases
1. Scaffold, config, DB, migrator, auth, vm file server, healthz, i18n.
2. Design system (DESIGN.md) and the new learner pages: path map home, course, day (live lessons), placement, me, review, certificate, login.
3. JSON API (attempt, progress, merge, placement) and guest progress in localStorage (same key, same shape).
4. Jobs, AI pipeline, autopilot (port the 24 tests), Node lab helper.
5. Admin: dashboard + autopilot panel, course page, lesson editor.
6. Keyboard layer: command palette, j/k navigation, status line.
7. Cutover: build script that installs Go once and caches it, RivetPanel app settings (start `./bin/learnlinux serve`, release `./bin/learnlinux migrate`), deploy, check, then delete `src/`.

## Must not break
- Every existing course, day, workbook, attempt key (`<dayId>:<exId>`, `review-<id>:<exId>`), setup marker (`/home/user/.ll-prepared-*`), guest key `ll-guest-progress-v1`, session cookie `ll_session`.
- COOP `same-origin` + COEP `credentialless` on pages that boot the lab; `/vm/*` with Range, ETag, brotli, CORP.
- Writing rules: plain short words, no em or en dashes, both languages for every string.
