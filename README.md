# Learn Linux: AI-written, hands-on Linux courses

A course site where an AI (DeepSeek, model `deepseek-flash`) writes Linux courses as daily workbooks. Learners practise every workbook in a real **Rocky Linux 9** that runs inside the browser, powered by [unkernel](https://github.com/pithings/unkernel) (Linux compiled to WebAssembly).

## How a course is made
1. **Create the course.** An admin gives a title, goal, level and number of days on `/admin`, or picks one from **Suggest courses**.
2. **Plan.** The AI plans the days. Each day lists the concepts it introduces and the ones it reinforces, with stable ids such as `cmd.ls.flag.l` or `awk.nr`.
3. **Write.** **Approve & write all** (or **Write next day**) writes the days in order. Each day's prompt carries the course memory: every concept taught on earlier days and in prerequisite courses, plus summaries of the last few days. So Day 3 builds on Days 1–2 instead of repeating them.
4. **Verify.** Every exercise is checked in a fresh lab VM on the server:
   - `setup` runs as root;
   - `check` must **fail**;
   - the reference `solution` runs;
   - `check` must **pass**.
   
   Example commands are run too, so the output shown on the page is real. Failures go back to the AI, with up to 3 repair rounds; anything still broken goes to *needs review*.
5. **Translate.** A second AI pass translates the prose (en ⇄ ka). Commands and code are never translated.

## Learners
- Workbook on the left, terminal on the right.
- **Check** runs the exercise's checker inside your own VM. Hints unlock one at a time.
- The lab keeps your files in IndexedDB across visits. **Reset** wipes them.
- Progress is kept per account (GitHub or Google sign-in), or in `localStorage` for guests. Guest progress merges into the account when you sign in.
- Concept strength is tracked from exercise results. The profile can generate a **personal review workbook** for weak concepts.
- Course release modes:
  - all days at once;
  - each day after the previous one is finished;
  - one day per calendar day.

## Layout
| Path | What |
|---|---|
| `src/lib/server/ai/` | prompts, LLM client (with cost log), planner, writer, verifier, translator |
| `src/lib/server/jobs.ts` | Postgres job queue and worker (one job at a time; VMs need memory) |
| `src/lib/vm/` | browser lab (unkernel/web) and xterm.js terminal |
| `src/lib/workbook.ts` | workbook schema (zod), shared by server and browser |
| `rootfs/rocky9/` | lab image recipe: Dockerfile, `kw-init`, `build.sh` → `out/rocky9.erofs` |
| `tools/lab-check.mjs` | per-topic probes of the image ([docs/lab-support.md](docs/lab-support.md)) |
| `tools/manifest.mjs` | writes `src/lib/server/ai/manifest.json` (what the AI may use) |

## Develop
```bash
docker run -d --name learn-linux-pg -e POSTGRES_PASSWORD=dev -e POSTGRES_DB=learnlinux -p 55432:5432 postgres:17-alpine
cp .env.example .env   # then set AI_API_KEY
rootfs/rocky9/build.sh  # or set vm.lock.json url to a released image
npm install && npm run db:migrate && npm run dev
```
Sign in with **Sign in as admin (dev)** (needs `DEV_LOGIN=1`), then open `/admin`.

## Environment
| Variable | Purpose |
|---|---|
| `DATABASE_URL` | Postgres |
| `ORIGIN` | public URL, e.g. `https://linux.xenyc.ge` |
| `AI_API_KEY`, `AI_BASE_URL`, `AI_MODEL` | OpenAI-compatible endpoint (default DeepSeek `deepseek-flash`) |
| `AI_PRICE_IN`, `AI_PRICE_CACHED`, `AI_PRICE_OUT` | USD per 1M tokens, for the cost view |
| `ADMIN_EMAILS` | comma-separated admin emails |
| `GITHUB_CLIENT_ID/SECRET`, `GOOGLE_CLIENT_ID/SECRET` | OAuth (callback `/auth/<provider>/callback`) |
| `DEV_LOGIN` | `1` enables the local admin login (never in production) |
| `VM_IMAGE_PATH`, `VM_MEMORY_MIB` | server verifier image path and VM memory |
| `VM_IMAGE_TOKEN` | optional token for downloading a private release asset at build time |

## Deploy (RivetPanel)
App site, framework `sveltekit-node`, with a PostgreSQL service and release command `npm run db:migrate`. The build runs `scripts/fetch-vm.mjs`, which downloads the lab image pinned in `vm.lock.json`.

## Lab limits
These topics can't run in the lab and are taught with explanations and quizzes instead: systemd, SELinux, the firewall, xfs and LVM. See [docs/lab-support.md](docs/lab-support.md).

## Licenses
The files in `rootfs/rocky9/files/` are adapted from unkernel's Debian image (GPL-2.0-or-later, see their SPDX headers). The lab image bundles Rocky Linux packages under their own licenses. The `unkernel` npm package is MIT AND GPL-2.0-only.
