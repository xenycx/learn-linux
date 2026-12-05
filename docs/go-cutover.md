# Switching production to the Go server

The Go server (`bin/learnlinux`) replaces the SvelteKit app. It uses the same
database, the same env vars, the same cookies and the same `/vm/*` files, so
learners stay signed in and keep their progress.

`scripts/rivet-build.sh` builds **both** apps. The start command decides which
one runs. Switching and switching back are both a start command change.

## Before
1. No AI job is running (`/admin`, Recent jobs). A restart re-queues a running
   job, which is safe but costs extra.
2. `go-rewrite` is merged into `main` and pushed. RivetPanel builds it.
   - This deploy still starts the old app (`node build`).
   - The first build downloads Go once (about 70 MB) and builds the binary:
     a few extra minutes. Later builds skip it when no Go file changed.
   - Migration `0006_reject_ideas` runs. It only adds columns; the old app
     ignores them.
3. Check the old app still works: `/healthz` says `ok`.

## Switch
1. In RivetPanel, app "Learn Linux", set the start command to
   `node server.mjs` (instead of `node build`). The Node runtime only allows
   `node` as the command, so `server.mjs` runs `bin/learnlinux serve`. Keep everything else:
   build `sh scripts/rivet-build.sh`, release `npm run db:migrate`, health `/healthz`.
2. Restart. The build is cached, so this takes about 15 s.
3. Check:
   - `/healthz` returns `ok`.
   - `/en`, `/ka`, a course page, a day page and `/en/placement` return 200.
   - A day page boots the lab in the browser.
   - Sign in with GitHub works, and `/admin` opens.
   - Logs show `lab: N machines in X s` after the first lab check or job.

## Switch back
Set the start command back to `node build` and restart. Nothing else changes.

## Later, once Go has run well for a while
- Remove the vite build from `rivet-build.sh` (call `node scripts/fetch-vm.mjs`
  there instead, since the vite build is what fetches the lab image today).
- Remove the SvelteKit app (`src/`, `svelte.config.js`, `vite.config.ts`) and
  its npm packages. Keep `drizzle/`, `unkernel` and the font packages.
- Env vars only the old app used: `ADDRESS_HEADER`, `HOST_HEADER`,
  `PROTOCOL_HEADER`, `BODY_SIZE_LIMIT`, `NODE_OPTIONS`. Harmless to keep.
- Update CLAUDE.md for the Go layout.
