# Plan: from Learn Linux to many subjects

Status: draft for the owner. Date: 2026-12-08.
Scope: Go server only (`cmd/learnlinux`, `internal/*`, `web/*`). The SvelteKit app in `src/` stays as the fallback and is not changed.

## 0. Goals and rules

- Keep everything that works today: Linux courses, the Rocky 9 lab, placement, certificates, coins, streaks, badges, the autopilot.
- Add subjects (Linux, Git, Python, SQL, networking, math, languages...). Each subject has its own learning path, ideas, placement test and certificates.
- AI still writes everything. The autopilot builds every subject with no admin clicks.
- Two languages, Georgian by default (informal "შენ"). Plain words, no long dashes.
- Every push to `main` keeps production working. Schema changes add things first (expand) and remove nothing until much later (contract).
- No slow rebuilds: watch what `scripts/rivet-build.sh` hashes (see Phase 0).

### What I found in the code (facts this plan builds on)

| Area | Where | What matters |
|---|---|---|
| Prompts | `internal/ai/prompts.go` | `LAB`, `STYLE`, `CONCEPT_IDS`, `CONTRACT`, `SCHEMA`, `PlannerSystem`, `WriterSystem`, `RepairUser`, `TranslateSystem`, `SuggestSystem`, `ReviewSystem`, `PlacementSystem`. All Linux-only. Golden test `TestPromptsMatchTS` with `internal/ai/testdata/prompts.json`. |
| Pipeline | `internal/ai/generate.go` | `PlanCourse` (loads the whole `concepts` catalog, `limit 800`), `memoryFor` (prereq concepts + earlier days + last 3 summaries), `WriteDay` (verify, repair up to `MaxRepairs` = 3), `TranslateDay`, `SuggestCourses` (the whole catalog as one path), `WriteReview`, `WritePlacementBank`. |
| Verifier | `internal/lab/lab.go`, `lab/server.mjs` | `Client.Verify(ctx, wb, ev)` posts the workbook to the Node helper. One lock, worker VMs, snapshot restore. `VerifyVersion` = 1. |
| Workbook | `internal/workbook/workbook.go` | One `Section` struct: explain, example, flags, try, exercise, quiz. Exercises have bash `setup`, `check`, `solution`. `TestStoredWorkbooks` guards old data. |
| Autopilot | `internal/autopilot/core.go` | Pure `Decide(Snapshot)`. One global path: `Courses` and `Ideas`. 25 tests in `core_test.go`. `autopilot.go` `Snapshot()` and `run()`. |
| Path | `internal/learn/path.go` | `OrderPath`, `Depths` (ignores unknown prereq ids), `NextCourse`, `UnlockedBy`. `store.go` `PathCourses`, `PlacementAvailable`, `UsableBanks`. |
| Pages | `internal/web/pages.go` | Routes `/{lang}`, `/{lang}/c/{slug}`, `.../day/{n}/{step}`, `/{lang}/placement`. `home()` shows one path. `day()` builds the client config for `web/js/day.ts`. |
| Browser lab | `web/js/lab.ts`, `web/js/day.ts`, `web/js/placement.ts` | `lab.setupOnce`, `lab.exec(check, 'user')`, the dock with the terminal. |
| Certificates | `internal/social/certs.go` | Course certs plus path certs: `Paths` = basics, admin, advanced, by `brief->>'level'` over all courses. The `sig` HMAC covers `path_id`. |
| Lab image | `internal/ai/manifest.json` | Rocky 9 already has `python3` (3.9), `git`, `sqlite`, `perl`, `jq`, `make`, `vim`, `tmux`. So Git, SQLite and Python on the command line can run in today's VM with no new runtime. |
| Migrations | `drizzle/`, `internal/db/migrate.go`, `scripts/migrate.mjs` | Hand-written SQL plus `meta/_journal.json`. An entry runs only if its `when` is newer than the last applied one. |
| Build | `scripts/rivet-build.sh` | The vite hash includes `drizzle/` and `scripts/`. Today a new migration file triggers a full vite build of the fallback app. |

---

## 1. Data model

### 1.1 New idea: a subject

A **subject** is a topic area with its own path (Linux, Git, Python...). Courses belong to one subject. The subject decides the default practice kind and the AI prompt pack.

### 1.2 Migration `0010_subjects` (expand only)

Migration `0009_profile_looks` is the profile looks work (journal `when` = 1796500000000). Ours is `0010_subjects`.

> Important: in `drizzle/meta/_journal.json`, the `when` of `0010_subjects` must be **larger than the `when` of `0009`**. `db.Migrate` and drizzle's migrator skip any entry whose `when` is not newer than the last applied one. Use `when` = 1796510000000 or later.

```sql
CREATE TABLE "subjects" (
  "id" text PRIMARY KEY NOT NULL,              -- url slug: linux, git, python, sql
  "title" jsonb NOT NULL,                      -- {"en": "Linux", "ka": "ლინუქსი"}
  "tagline" jsonb DEFAULT '{}'::jsonb NOT NULL,
  "summary" jsonb DEFAULT '{}'::jsonb NOT NULL,
  "accent" text DEFAULT '#ffb547' NOT NULL,     -- hex, from the approved list (section 5)
  "glyph" text DEFAULT '>_' NOT NULL,           -- 1 to 3 mono characters, like badge glyphs
  "practice" text DEFAULT 'vm' NOT NULL,        -- vm | python | sql | js | answer | none
  "pack" text DEFAULT 'generic' NOT NULL,       -- prompt pack id in code (section 3)
  "scope" text DEFAULT '' NOT NULL,             -- English: what the subject covers (for suggest)
  "foundation" text DEFAULT '' NOT NULL,        -- English: the first course for an empty subject
  "status" text DEFAULT 'draft' NOT NULL,       -- draft | building | live | archived
  "position" integer DEFAULT 0 NOT NULL,
  "settings" jsonb DEFAULT '{}'::jsonb NOT NULL,-- per-subject autopilot settings (section 4)
  "created_at" timestamp with time zone DEFAULT now() NOT NULL
);
--> statement-breakpoint
INSERT INTO "subjects" ("id","title","tagline","accent","glyph","practice","pack","status","position")
VALUES ('linux', '{"en":"Linux","ka":"ლინუქსი"}', '{"en":"A real Rocky Linux 9 in your browser.","ka":"ნამდვილი Rocky Linux 9 შენს ბრაუზერში."}',
        '#ffb547', '>_', 'vm', 'linux', 'live', 0);
--> statement-breakpoint
ALTER TABLE "courses" ADD COLUMN "subject_id" text DEFAULT 'linux' NOT NULL REFERENCES "subjects"("id");
--> statement-breakpoint
ALTER TABLE "course_ideas" ADD COLUMN "subject_id" text DEFAULT 'linux' NOT NULL REFERENCES "subjects"("id");
--> statement-breakpoint
ALTER TABLE "concepts" ADD COLUMN "subject_id" text DEFAULT 'linux' NOT NULL;
--> statement-breakpoint
ALTER TABLE "review_workbooks" ADD COLUMN "subject_id" text DEFAULT 'linux' NOT NULL;
--> statement-breakpoint
ALTER TABLE "autopilot_log" ADD COLUMN "subject_id" text;
--> statement-breakpoint
ALTER TABLE "certificates" ADD COLUMN "subject_id" text DEFAULT 'linux' NOT NULL;
--> statement-breakpoint
ALTER TABLE "glossary" ADD COLUMN "subject_id" text DEFAULT '*' NOT NULL;
--> statement-breakpoint
CREATE TABLE "user_subjects" (
  "user_id" text NOT NULL REFERENCES "users"("id") ON DELETE cascade,
  "subject_id" text NOT NULL REFERENCES "subjects"("id"),
  "started_at" timestamp with time zone DEFAULT now() NOT NULL,
  "last_at" timestamp with time zone DEFAULT now() NOT NULL,
  CONSTRAINT "user_subjects_pk" PRIMARY KEY ("user_id","subject_id")
);
--> statement-breakpoint
CREATE INDEX "courses_subject" ON "courses" USING btree ("subject_id","published");
--> statement-breakpoint
CREATE INDEX "course_ideas_subject" ON "course_ideas" USING btree ("subject_id","used");
```

Notes:
- `ADD COLUMN ... DEFAULT 'linux' NOT NULL` is a metadata change in Postgres 11+ (no table rewrite). The tables are small. The FK check on `courses` is quick.
- The glossary keeps its primary key `en`. `subject_id = '*'` means shared. Existing terms are general tech words, so they stay shared. A later migration can move to a `(subject_id, en)` key if two subjects need different words for one term.
- **Per-course practice override:** no column. It goes in `courses.settings` jsonb as `"practice"`, next to `release` and `translate`. Code reads `coalesce(c.settings->>'practice', s.practice)`.
- **Placement banks:** no change. They are keyed by `course_id`, and the subject comes from the course.
- **Activity, coins, streaks, badges:** no change. The subject comes from `activity.course_id -> courses.subject_id` when needed.
- **`jobs`:** no column. New jobs carry `"subjectId"` in `payload`. Old jobs without it mean `linux`.
- **Spend per subject** with no new column: `select coalesce(j.payload->>'subjectId', co.subject_id, 'linux'), sum(a.cost_usd) from ai_calls a left join jobs j on j.id = a.job_id left join courses co on co.id = (j.payload->>'courseId')::int where a.created_at > now() - interval '24 hours' group by 1`.

### 1.3 How existing Linux data moves (zero downtime)

1. The migration runs as the release command, before the new binary starts. The old binary keeps working on the new schema, because every new column has a default and old inserts get `linux`.
2. Every course, idea, concept, review and certificate becomes `linux` through the defaults. No backfill job is needed.
3. Path certificates: the existing `path_id` values `basics`, `admin` and `advanced` stay **as they are**, because the `sig` HMAC covers `path_id`. Rule in code: on a `linux` cert, a `path_id` with no dot is the Linux path. New subjects use `<subject>.<level>` (for example `python.beginner`).
4. Rollback: the SvelteKit fallback (`node build`) ignores the new columns and still shows every course as one path. Rolling back the Go binary to an older commit also works, because nothing was renamed or dropped.
5. Contract step, much later and optional: drop the `DEFAULT 'linux'` on `courses.subject_id` and `course_ideas.subject_id` once every writer sets it. Not needed for correctness.

### 1.4 Concepts across subjects

- `concepts.id` stays globally unique. A shared id like `git.commit` is the same idea whatever subject taught it. That is good for memory: a Git learner who took Linux courses "knows" `cmd.ls`.
- `concepts.subject_id` is the subject that first wrote the concept. It is used to **filter the planner catalog** (today `PlanCourse` sends up to 800 ids from every subject).
- Each pack sets a namespace rule for generic ideas so they don't clash. Linux keeps `concept.<idea>`. Python uses `py.<feature>` and `py.concept.<idea>`, SQL uses `sql.<keyword>`, math uses `math.<topic>`. The regex in `workbook.go` already allows this.

---

## 2. Practice environments ("practice kinds")

### 2.1 Kinds

| Kind | Learner works in | Runs where | Verifier (server) | Browsers | Server cost | Fit |
|---|---|---|---|---|---|---|
| `vm` (today) | terminal, Rocky 9 | unkernel in the tab | Node helper, VM per check, ~640 MB | Chrome 137+, Firefox 153+, Safari 27+ (JSPI) | high, one at a time | Linux, Git, SQLite CLI, Python CLI, networking (loopback) |
| `python` | code editor + output | Pyodide in a Web Worker | Pyodide in a Node worker thread, ~200 to 300 MB | all modern browsers | medium | Python basics to intermediate |
| `sql` | SQL editor + result table | sql.js (SQLite wasm, ~1.2 MB) | sql.js in Node, ~50 MB | all | tiny | SQL |
| `js` | code editor + console | sandboxed Worker (no DOM) or a sandboxed iframe (DOM) | Node worker with `resourceLimits` and a timeout (or QuickJS wasm) | all | small | JavaScript basics |
| `answer` | a typed answer box | pure TS | pure Go | all | none | math, languages, theory drills |
| `none` | reading + quiz only | nothing | nothing | all | none | concept subjects, history |

Being honest about limits:
- **The VM** needs JSPI browsers and a 144 MB image. Fine for Linux learners. It is a big ask for someone who only wants Python. That is the main reason for Pyodide.
- **Pyodide:** about 6 to 10 MB on the first visit (core plus stdlib), then cached. Python 3.12+ (the VM has 3.9, so the two differ). No network, no threads, no `subprocess`. `input()` works through SharedArrayBuffer, which we already have (COOP/COEP in `ServeHTTP`). numpy and pandas are optional wasm packages of 8 to 30 MB: keep them out of v1.
- **sql.js** is SQLite only. A Postgres-flavoured course would need PGlite (~3 MB gz). That is a later option.
- **JS:** safe in a sandboxed iframe (`sandbox="allow-scripts"`, no same-origin). DOM and HTML/CSS courses come later.
- **Server (2 GiB, 1 CPU):** never run two verifiers at once. The job queue already runs one job at a time, and the Node helper has one lock. Pyodide loads once per verify job and stays in its worker until the job ends.
- **Math:** answers the AI gives can be wrong. For math, the exercise also carries a `compute` field (a Python expression). The verifier evaluates it in the VM's `python3` (0.3 s snapshot restore) or in Pyodide, and it must equal the answer.
- **Languages:** no speech in v1. Browser `speechSynthesis` has no Georgian voice, but foreign target languages mostly work. Typed answers only.

### 2.2 Where the kind is set

- `subjects.practice` is the default for the subject.
- `courses.settings.practice` overrides it for one course (for example a "Python on Linux" course in the Python subject, run in the VM).
- `DayPlan.Lab` keeps its two values: `"terminal"` now means "hands-on in this course's practice kind", and `"concept"` means no exercises. No change to stored plans.
- Helper: `learn.PracticeOf(c Course, s Subject) string` in Go, and `coalesce(c.settings->>'practice', s.practice)` in SQL.

### 2.3 Workbook changes (additive, all optional)

In `internal/workbook/workbook.go`, `Section` gets:

| Field | JSON | Used by | Meaning |
|---|---|---|---|
| `Starter` | `starter` | python, sql, js | code shown in the editor at start (and after Reset) |
| `Mode` | `check_mode` | sql, python | `script` (default), `output` (learner's output must equal the solution's output), `rows` (SQL result sets equal; `ordered` flag) |
| `Accept` | `accept` | answer | accepted answers (normalized: trim, case, spaces, Georgian/Latin digits) |
| `Tolerance` | `tolerance` | answer | numeric tolerance (math) |
| `Compute` | `compute` | answer (math) | Python expression that must equal the answer |

- `MarshalJSON` writes these only when set, so old workbooks marshal byte-identical. `TestStoredWorkbooks` must still pass.
- `Validate()` stays kind-blind (stored data must always parse). Kind rules live in a new `ai.validateFor(kind, wb)` called from `parseWorkbook`: for example, `answer` needs `accept`, and `python` needs `check`.
- `Prose()` must **not** return `starter`, `accept` or `compute`: code and answers are not translated. Language subjects are the exception (section 3.4).

### 2.4 One verifier contract for every kind

The steps stay the same for every kind. Only the runner changes.

| Step | vm (today) | python / js | sql | answer |
|---|---|---|---|---|
| 1. setup runs OK | bash as root | code that creates files and data in the runtime FS | SQL that creates tables and rows | none |
| 2. check FAILS right after setup | bash as user | check runs against the `starter` code | learner query = `starter` (or empty) must not match | empty answer and a wrong answer fail |
| 3. solution runs | bash as user | solution replaces the learner code | solution query | `solution` must be in `accept` |
| 4. check PASSES | bash as user | check runs against the solution | rows of solution match | `compute` equals the answer (math) |
| 5. examples run, output captured | yes | yes | yes (table) | n/a |
| 6. all setups together in page order | yes | no (each exercise has its own fresh namespace) | yes (one DB per day) | n/a |

The Python check harness (the same in the browser and on the server): learner code runs in namespace `ns` with stdout captured into `out`. Then `check` runs with `ns`, `out` and the files in scope. It passes if it raises nothing, and fails on `AssertionError("short message")`, whose message is shown to the learner.

### 2.5 Code layout

Go:
- New package `internal/practice`:
  - `type Verifier interface { Verify(ctx, kind string, wb *workbook.Workbook, ev lab.Events) (*lab.Result, error); Busy(ctx) bool }`
  - `Kinds` table: name, `NeedsHelper bool`, `Version int`.
  - The `answer` and `none` verifiers are pure Go. `vm`, `python`, `sql` and `js` go to the Node helper.
- `internal/ai/run.go`: the `Lab` interface gets a `kind` parameter (`Verify(ctx, kind, wb, ev)`). `Deps.verify` resolves the kind from the course.
- `internal/lab/lab.go`: `Client.Verify` sends `{"kind": kind, "workbook": wb}`.
- **Verifier versions per kind:** `lab.VerifyVersion` becomes `practice.Versions = map[string]int{"vm": 1, ...}`. `course_days.verified_with` stays one int, read as "the version of this day's kind". The stale check in `autopilot.Snapshot` and `ai.StaleDays` becomes `verified_with < coalesce(($1::jsonb ->> <kind expr>)::int, 0)`, with the map passed as jsonb. Bumping Python no longer re-checks every Linux day.

Node helper (`lab/server.mjs`):
- `POST /verify {kind, workbook}` dispatches to `lab/kinds/vm.mjs` (today's code moved), `python.mjs`, `sql.mjs` and `js.mjs`. All of them sit behind the same lock. Each non-VM runtime runs in a worker thread that ends after the job.

Browser:
- `web/js/runner.ts` defines one `Runner` interface: `boot()`, `setupOnce(key, setup, o)`, `exec(code, who)`, `reset()`, `state`, events.
- `web/js/lab.ts` already fits this, so it becomes the `vm` runner.
- New runners: `py.ts` (Worker + Pyodide), `sqlrun.ts`, `jsrun.ts`, `answer.ts`.
- `web/js/day.ts` and `web/js/placement.ts` call the runner, not `lab`, directly. The server passes `"practice": kind` in `d.Client` (built in `pages.go` `day()` and `placement.go`).
- The dock (`day.html` `aside.dock`) shows either the terminal or an editor + output pane. Editor v1: a `<textarea>` with the mono font, tab handling and line numbers. CodeMirror 6 can come later if needed (about 150 KB).

Runtime files:
- Pinned in a new `runtimes.lock.json` (url + sha256 per runtime, like `vm.lock.json`).
- Fetched into `vm/rt/<name>/` by `scripts/fetch-vm.mjs`, and served by the existing `serveVM` with Range and brotli (add a `/vm/rt/{name}/{file}` route).
- Not npm dependencies, so `package-lock.json` doesn't change and `npm ci` is not triggered. Node loads `vm/rt/pyodide/pyodide.mjs` by file path.

---

## 3. AI pipeline: subject-aware prompts

### 3.1 Prompt packs

New file set `internal/ai/packs.go` plus `internal/ai/packs/<id>.go`:

```go
type Pack struct {
    ID          string
    School      string // "hands-on Linux school"
    Env         func(s Subject) string // today's LAB block for linux; PYENV, SQLENV...
    ConceptIDs  string // today's CONCEPT_IDS for linux
    LabRule     string // when a day is "concept" vs hands-on
    Teaching    string // writer TEACHING RULES (flags + mnemonics only in linux)
    Contract    string // per practice kind (today's CONTRACT is the vm one)
    Schema      string // allowed section types + new fields per kind
    Scope       string // suggest: "Linux is vast: ..." (falls back to subjects.scope)
    Foundation  string // suggest: first course for an empty subject (falls back to subjects.foundation)
    PlaceTasks  string // placement task rules per kind
    Audience    string // translate: "sysadmins" -> "developers", "students"...
    CodeLang    bool   // false for language subjects (see 3.4)
}
```

- `PackFor(subject)` returns `packs[subject.Pack]`. If there's none, it uses the **generic pack**, which builds the texts from the subject row (`title.en`, `scope`, `foundation`, `practice`). So the owner can add a subject in admin with no deploy. Hand-tuned packs come later for the big subjects.
- Every prompt function gets the pack: `PlannerSystem(p Pack)`, `WriterSystem(p Pack, lang)`, `SuggestSystem(p Pack)`, `PlacementSystem(p Pack, lang)`, `TranslateSystem(p Pack, from, to, glossary)`, `ReviewSystem(p Pack, lang)`.
- **The Linux pack holds today's strings byte for byte.** `TestPromptsMatchTS` keeps checking `testdata/prompts.json` through `packs["linux"]`, so a Linux prompt can't drift by accident.
- `STYLE` stays global and unchanged in every pack. The badge part of the planner stays in every pack. The `crew` field is only asked for when the pack has a crew (Linux).
- `RepairUser` and `PlacementRepairUser` say "lab machine". Change that to `p.EnvName` ("lab machine", "Python runner"...), with the Linux text unchanged.

### 3.2 Exercise contract per kind (short form for the packs)

- `vm`: today's `CONTRACT`, unchanged.
- `python`: "setup: Python that prepares files under `/work/<exercise-id>/` and data. starter: code the learner starts from. check: Python run after the learner's code, with `ns` (their globals) and `out` (their printed output). Use `assert cond, "short helpful sentence"`. Check the RESULT, accept every correct way, and fail on the starter. solution: full code using only known concepts. No network, no input() unless the task says so."
- `sql`: "setup: SQL that creates and fills tables (SQLite). starter: a query to begin with or empty. check_mode rows: the learner's result must equal the solution's (say if order matters). For changes (INSERT/UPDATE), use check_mode script: a check query that returns one row with 1 when solved."
- `js`: same as python, with `assert` from a tiny helper we inject.
- `answer`: "accept: every correct form. For numbers, give `tolerance`. For math, give `compute` as one Python expression. Hints lead to the method, not the number."

### 3.3 Memory across days (per subject)

- `memoryFor` doesn't change: course days + prereq courses + the last 3 summaries.
- Prereqs may point to **another subject** (for example Git needs Linux "Shell basics"). `Depths` and `OrderPath` already ignore ids not in the list, so ordering stays per subject while memory still uses those concepts.
- `PlanCourse` catalog: `select id from concepts where subject_id = $1 or id = any($2) limit 800`, where `$2` is the prereq concepts. This means fewer tokens and no Linux noise in a Python plan.
- `SuggestCourses`: path text from the **subject's** courses only. Ideas and rejected ideas are filtered by `subject_id`. Add one line to `SuggestUser`, only when other subjects exist: "OTHER SUBJECTS ON THIS SITE (do not propose courses that belong there): Git, Python, SQL". This keeps the Linux autopilot from writing a Git course once Git exists. The golden test passes an empty list, so Linux text with no other subjects is unchanged.
- `WriteReview`: weak concepts are grouped by `concepts.subject_id`, and one review is written per subject. `review_workbooks.subject_id` picks the pack.
- `TranslateDay`: glossary `where subject_id in ($1, '*')`.

### 3.4 Language subjects (special)

- "Commands, code and output stay in English" becomes a pack field. For a German course for Georgians, the explanations are Georgian or English (the UI language) and the target language appears in examples, `accept` lists and quiz options.
- `Prose()` must not translate target-language strings. The pack marks those fields (`accept`, quoted examples), so translate only touches the explanation fields.
- This is the riskiest pack. It ships last (Phase 6).

### 3.5 Cost estimates (DeepSeek flash, numbers from CLAUDE.md)

| Step | Today (Linux) | Code runners | answer / none |
|---|---|---|---|
| Plan | ~$0.02 | ~$0.02 | ~$0.02 |
| One day (write + repairs + translate) | ~$0.05 | ~$0.05 | ~$0.03 |
| Suggestion run | ~$0.02 | ~$0.02 | ~$0.02 |
| Placement bank | $0.01 to $0.03 | $0.01 to $0.03 | ~$0.01 (quizzes only) |
| **First course of a new subject** (6 days) | | about $0.40 | about $0.25 |
| **A path of 10 courses x 8 days** | | about $5 | about $3 |

- At the default $1/day: about 18 to 20 days written per day across all subjects. With 4 active subjects, each gets about 5 days per day.
- Prompt caching: keep each pack's system prompt byte-stable (no dates, no counters), so DeepSeek's prefix cache keeps working (`ai_calls.tokens_cached` shows it).
- Server verify time: VM about 1 to 3 min per day, Pyodide about 10 to 30 s, sql.js and answer under 2 s.

---

## 4. Autopilot

### 4.1 Settings

- Global (`settings` key `autopilot`, unchanged): `enabled`, `dailyBudgetUsd`, `tickMinutes`, `maxCourses` (now a **global** cap), `primaryLang`, `translate`, `release`, `autoPublish`.
- Per subject (`subjects.settings`): `autopilot` (bool, default false; true for linux), `weight` (default 1), `budgetUsd` (max per 24 h for this subject, 0 = no own cap), `maxCourses`, `minDays`, `maxDays`, `minIdeas` (default 3), `maxSuggestsPerDay` (default 4).
- Only subjects with `status` in (`building`, `live`) and `settings.autopilot = true` get work. `draft` and `archived` subjects are never touched.

### 4.2 Snapshot

```go
type SubjectSnap struct {
    ID          string
    Status      string
    Settings    SubjectSettings
    Spent24h    float64
    Suggests24h int
    Courses     []CourseSnap // this subject, oldest first
    Ideas       []IdeaSnap   // this subject, unused, oldest first
}
type Snapshot struct {
    Settings        Settings
    Force           bool
    Spent24h        float64
    BusyJobs        int
    RecheckFails24h int
    Subjects        []SubjectSnap
    // Legacy: when Subjects is empty, Courses/Ideas/Suggests24h form one subject "linux".
    Courses     []CourseSnap
    Ideas       []IdeaSnap
    Suggests24h int
}
```

The legacy fields mean all 25 tests in `core_test.go` keep passing with no edits.

### 4.3 New `Decide` (still pure)

1. Off and not forced: wait (as today).
2. Publish: every course in every subject (as today). A course in a `building` subject gets published but stays out of sight, because the subject is hidden.
3. Queue busy: wait (as today).
4. Re-check stale days across all subjects (as today, global).
5. **Fairness order:** sort the active subjects by `Spent24h / weight`, then fewest published courses, then `position`. An empty new subject has spent $0, so it goes first. That is the bootstrap.
6. For each subject in that order, run `decideSubject(sub, leftGlobal, leftSubject)`. Its body is today's steps 1 to 3 (continue the oldest unfinished course, create from a startable idea, keep `minIdeas` in stock), scoped to the subject:
   - `leftSubject = min(leftGlobal, sub.Settings.budgetUsd - sub.Spent24h)` when the subject has its own cap.
   - The empty-subject rule uses `len(sub.Courses) == 0`: only a beginner idea with no prereqs can start.
   - The `KindSuggest` action carries `SubjectID`.
   - Dismiss actions are collected from every subject.
   - The **first subject that returns a work action** (plan, generate, create, suggest) wins the tick. Only one job runs at a time anyway.
   - A subject that waits on its own budget doesn't block the next subject.
7. Placement banks: lowest priority, the first `NeedsBank` course across subjects, in fairness order.
8. Nothing to do: wait with a combined reason (for example "Linux: nothing to do; Git: budget reached").

`Action` gets `SubjectID string`. `run()` passes it to `ai.CreateCourse` (`NewCourse.SubjectID`), puts `"subjectId"` in job payloads (`plan_course`, `generate_course`, `suggest_courses`, `placement_bank`), and writes `autopilot_log.subject_id`.

### 4.4 New tests (`internal/autopilot/core_test.go`)

- [ ] Old tests unchanged (legacy single subject).
- [ ] Two subjects: the one with less spend per weight goes first.
- [ ] An empty active subject gets `suggest`, then a beginner `create` with no prereqs.
- [ ] A draft subject is never touched.
- [ ] A subject over its own budget waits, and the next subject still gets work.
- [ ] An unfinished course in subject A doesn't block a new subject B's first suggestion when A is over its budget.
- [ ] A cross-subject prereq title doesn't block a startable idea if that course exists in another subject. `byTitle` must look at all subjects' courses.
- [ ] Global `maxCourses` and subject `maxCourses` both hold.
- [ ] Dismissing a duplicate idea works per subject. A title may repeat across subjects (for example "Basics"), so the title map is per subject plus explicit prereq lookups.

---

## 5. URLs, navigation, UI, branding

### 5.1 URLs

| URL | Today | New |
|---|---|---|
| `/{lang}` | the Linux path | **hub**: continue card + subject cards. With exactly one `live` subject, it renders that subject's page as today ("single-subject mode"). |
| `/{lang}/{subject}` | (none) | subject landing: hero, path, placement CTA (today's `home.html` content, scoped) |
| `/{lang}/{subject}/placement` | (none) | placement for that subject |
| `/{lang}/placement` | placement | 302 to `/{lang}/linux/placement` if only Linux has banks, else a small subject picker |
| `/{lang}/c/{slug}/...` | course, day, certificate | **unchanged** (slugs are already globally unique, `courses_slug_unique`) |
| `/{lang}/cert/{id}`, `/cert/{file}`, `/og/...` | as today | unchanged |

- Go 1.22+ mux: `GET /{lang}/{subject}` is less specific than `/{lang}/me`, `/{lang}/login` and the rest, so existing routes win.
- Subject ids must not collide with the reserved words: `c, login, me, placement, review, shop, u, badges, cert, feed, people, boards, notifications, i, s, admin, api, vm, og`. Admin create validates this.
- Course URLs stay as they are. That means no redirects for courses, days or certificates, and no broken shared links.

### 5.2 Pages

- **Hub (`home.html` split into `hub.html` + `subject.html`):**
  - A "Continue" card for the last active subject/course (from `user_subjects.last_at`, or localStorage for guests).
  - Subject cards: glyph in the subject accent, title, tagline, course count, your progress meter, a "new" tag.
  - `building` subjects are hidden from learners and shown to admins with a "building" pill.
- **Subject page:** today's hero and path, using `learn.PathCourses(ctx, uid, subjectID)` (new subject argument). The crew shelf shows only when the pack has a crew (Linux).
- **Course and day pages:** a breadcrumb "Subject > Course > Day N of M". The `<body data-subject="python" style="--accent: #...">` comes from the course's subject.
- **Top bar:** a subject switcher popover next to the brand. It follows the "only one bar popover at a time" rule in `web/js/ui.ts`.
- **Day page dock:** the terminal for `vm`, the editor + output for code kinds, nothing for `answer` and `none` (the answer box is inline in the exercise card).

### 5.3 Look and feel

- Keep the dark ground, the mono type and the workshop/terminal personality. Amber (`--nav` `#ffb547`) stays the **site** accent on the hub and global pages.
- Each subject sets `--accent` only inside its own pages. Accents come from the existing family palette in `web/css/app.css`, so they already pass contrast on `#0e0e12`:

| Subject | Accent | Glyph |
|---|---|---|
| Linux | `#ffb547` (nav, amber) | `>_` |
| Git | `#ff8a4c` (users, orange) | `git` |
| Python | `#c6f36b` (help, lime) | `py` |
| SQL | `#5aa8ff` (network, blue) | `sql` |
| JavaScript | `#3dd6c6` (files, teal) | `js` |
| Networking | `#a98bff` (system, violet) | `ip` |
| Math | `#ff6fae` (text, pink) | `∑` |

- Glyphs, not brand logos (no trademark worries, matches the badge glyph style). They're drawn with the existing mono face.
- **Strings:** every new key goes in both `ka` and `en` in `internal/i18n/strings.json`. `i18n_test.go` guards missing keys and long dashes.
  - Linux-only keys become generic or take the subject name: `tagline`, `heroLead`, `heroTitle`, `footer`, `placementCta`, `placementLead`, `placementMeLead`, `joinToo`, `certBy`, `certExercisesChecked` (one per kind: `certChecked.vm`, `certChecked.code`, `certChecked.answer`), `path.*` (now "%s Basics path").
  - `labHello` stays for the VM.
  - `fGoal` ("Why you learn Linux") lives in the profile settings. Make it generic in Phase 3.

### 5.4 Site name

| Option | ka | Notes |
|---|---|---|
| **Workshop** (recommended) | **სახელოსნო** | PRODUCT.md already says "Linux Workshop". Drop "Linux" and keep the soul. Linux becomes "Linux Workshop" as a subject title. |
| Xenyc Learn | Xenyc Learn | matches the domain, but cold |
| Praktikumi | პრაქტიკუმი | Georgian word for hands-on training, nice locally, odd in English |
| Terminal School | ტერმინალის სკოლა | too Linux for math or languages |

- Keep the domain `learn.xenyc.ge` (already generic). No DNS or OAuth callback changes.
- The owner updates the GitHub OAuth app name and logo themselves.
- **Certificates:** `certIssuer` and `certIssuerOrg` are read at render time. Certificates issued before the rename date keep showing "Linux Workshop" through new keys `certIssuerLegacy` / `certIssuerOrgLegacy`, chosen by `issued_at < renameDate`. The signature is not affected (it doesn't cover the issuer).
- `static/brand/logo-512.png` and `logo.svg` (a bash face): keep for now. A new mark is a separate design task.

---

## 6. Social, profiles, coins, badges, streaks

| Thing | Global or per subject | Change |
|---|---|---|
| Streaks (`streaks`) | **global** | none. One habit, any subject counts. |
| Coins, wallet, shop | **global** | Terminal themes also color the code editor (`body[data-term]`). Profile banners and backgrounds stay global. |
| Activity, feed (`activity`) | global | Add a subject chip from `course_id -> subject_id`. Optional `?subject=` filter. |
| Activity days, heatmap | global | Optional subject filter later. |
| Boards | global + filter | `?subject=python` filters by activity on that subject's courses. |
| People "on your path" (`social.OnPath`) | already course-based | Works as is. Add a subject filter later. |
| Generic badges (`badges.go` `Catalog`) | global | unchanged |
| Course badges (`courses.badge`) | per course | unchanged (the planner writes them in every pack) |
| Crew + mastery badges (`crew-*`, `mastery-*`) | **Linux only** | Label them "Linux crew". Other packs may get their own crew later (open question). |
| New badges | | `subject-first` (first course done in a subject, one per subject, via `CourseBadges`-style dynamic list), `polyglot` (courses done in 3 subjects) |
| Course certificates | per course | unchanged. Text by practice kind. |
| Path certificates | **per subject** | `IssuePathCerts` loops over live subjects, filters `c.subject_id`, `path_id` = legacy ids for linux, `<subject>.<level>` for others, sets `certificates.subject_id`. |
| Placement (`course_passes`) | per course, test per subject | as in 5.1 |
| Weak concepts, reviews | per subject | `review_workbooks.subject_id` |
| Profile page | global | "Subjects in progress" strip. Profile interests (migration 0009) are already subject-neutral. |
| `users.fav_command` | Linux-flavoured | Open question. |

---

## 7. Admin

- [ ] `/admin/subjects`: list (status pill, courses, ideas, spend 24 h) and create/edit form:
  - titles ka/en, tagline, summary
  - accent (picker limited to the palette), glyph
  - practice kind, pack (dropdown of code packs + generic), scope, foundation
  - status, position
  - autopilot on/off, weight, budget, caps
- [ ] Subject status flow: `draft` -> `building` (autopilot works, hidden) -> `live` (visible) -> `archived` (hidden, read-only, existing learners keep access through course URLs).
- [ ] `/admin` home: subject chips filter the course list.
  - The Autopilot panel gets one row per subject: on/off, spent/budget, courses, ideas, next step.
  - Activity log lines get a subject tag (`autopilot_log.subject_id`).
- [ ] New-course form: subject select (default = current filter), practice override (writes `settings.practice`), prereqs from any subject (cross-subject marked).
- [ ] Ideas: per subject, "Suggest for this subject" button (job payload `subjectId`). Reject flow unchanged.
- [ ] Course page: "Move to subject" (updates `courses.subject_id` and its ideas; warns if certificates exist, which stay valid).
- [ ] Lesson editor (`/admin/days/{id}`, `admin_day.go` `adminDayCheck`): "Check in VM" becomes "Check" and calls the kind's verifier. The Edit tab shows `starter`, `accept`, `tolerance`, `compute`, `check_mode` for the kinds that use them.
- [ ] AI spend page: grouped by subject (query in section 1.2).
- [ ] Re-check buttons: per subject and per kind.

---

## 8. Phases

Every phase is safe to push on its own. Before each push, check that no AI job is running (see CLAUDE.md "Working with production safely"). After each deploy: `/healthz` ok, a course page 200, `/en/placement` 200, and in later phases `/en/linux` 200.

### Phase 0: Prep (risk: very low, about 0.5 day)

- [ ] `scripts/rivet-build.sh`: remove `drizzle` from the vite `src` hash, so a new migration doesn't rebuild the fallback app. Go-only pushes then build in about 2 min, as now.
- [ ] Profile looks (`0009`) merged first.
- [ ] Owner answers the questions in section 9 (at least 1, 2, 3, 5).
- Ships: nothing visible.

### Phase 1: Subjects in the data, Linux only (risk: low, about 2 to 3 days)

- [ ] Migration `0010_subjects` (section 1.2) + journal entry with the right `when`.
- [ ] `internal/learn`: a `Subject` type and `Store.Subjects`, `Store.SubjectByID`. `PathCourses(ctx, uid, subjectID)` (empty = all, for the old callers). `PracticeOf`.
- [ ] `ai.NewCourse.SubjectID` (default `linux`). Every insert into `courses` and `course_ideas` sets it.
- [ ] Routes: `/{lang}/{subject}` and `/{lang}/{subject}/placement` render today's home and placement scoped to the subject. `/{lang}` stays exactly as today (single-subject mode).
- [ ] `/admin/subjects` read-only list.
- [ ] Tests: `go test ./...`. Add a store test that `PathCourses` with `linux` equals the old result.
- Ships: `/ka/linux` works. Everything else is identical.

### Phase 2: Packs + multi-subject autopilot, VM only (risk: medium, about 4 to 5 days)

- [ ] `internal/ai/packs.go`: the Linux pack (today's text), the generic pack, `PackFor`. All prompt functions take a pack. `TestPromptsMatchTS` passes through the Linux pack.
- [ ] Pipeline uses the pack of the course's subject: `PlanCourse` (filtered catalog), `WriteDay`, `TranslateDay` (glossary filter), `SuggestCourses(ctx, r, subjectID)`, `WriteReview`, `WritePlacementBank`.
- [ ] Job payloads carry `subjectId`. Old jobs default to `linux`.
- [ ] Autopilot: `SubjectSnap`, the new `Decide`, the new tests (4.4), `Snapshot()` reads subjects, per-subject spend, `run()` passes `SubjectID`.
- [ ] Admin: subject create/edit form, per-subject autopilot rows, subject filter, ideas per subject, the new-course form with subject.
- [ ] A hand-written **Git pack** (practice `vm`; git is in the image). Create subject `git` as `building` with autopilot on. Let it write 2 or 3 courses. The owner reviews them in admin.
- Ships: no learner change. Git is being built, hidden.

### Phase 3: Multi-subject UI, branding, Git goes live (risk: medium, about 3 to 4 days)

- [ ] `hub.html`, `subject.html`, subject switcher, breadcrumb, `--accent` per subject, glyphs.
- [ ] Generic strings and the rename (5.3, 5.4), legacy cert issuer keys.
- [ ] Placement per subject, `/{lang}/placement` redirect or picker.
- [ ] Path certificates per subject (`IssuePathCerts`), `certificates.subject_id`.
- [ ] Feed subject chips, boards filter, `subject-first` and `polyglot` badges.
- [ ] Screenshots of hub, subject, course, day, placement and cert pages in both languages, desktop and mobile, before the push (CLAUDE.md UI rules).
- [ ] Set Git to `live`.
- Ships: the site is multi-subject with Linux + Git.

### Phase 4: Practice kinds framework + `answer` and `none` (risk: medium, about 3 days)

- [ ] Workbook optional fields (2.3). `TestStoredWorkbooks` still passes. `ai.validateFor(kind)`.
- [ ] `internal/practice` with the `answer` and `none` verifiers in Go. Per-kind verifier versions, stale query with a jsonb map.
- [ ] `web/js/runner.ts`. `lab.ts` becomes the vm runner. `day.ts` and `placement.ts` use the runner. The `answer` runner and its UI.
- [ ] Contracts for `answer` in the packs. A **math pack** (practice `answer`, `compute` checked with VM python3).
- Ships: a math subject can start as `building`.

### Phase 5: Code runners (risk: high, about 1.5 to 2 weeks, three pushes)

- [ ] 5a **SQL** (smallest): `runtimes.lock.json` + fetch into `vm/rt/sqljs/`, `lab/kinds/sql.mjs`, `web/js/sqlrun.ts`, the editor + result table UI, SQL pack, SQL subject `building` -> `live`.
- [ ] 5b **Python**: Pyodide pinned, `lab/kinds/python.mjs` in a worker thread, `web/js/py.ts` in a Worker, `input()` through SharedArrayBuffer, Python pack, subject `building` -> `live`. Measure the server's peak memory while verifying (log line like today's `lab: N machines in X s, server memory Y MB`).
- [ ] 5c **JavaScript**: Worker sandbox, `lab/kinds/js.mjs` with `resourceLimits`, JS pack.
- Ships: SQL, then Python, then JS.

### Phase 6: Languages and extras (risk: high, optional, about 1 week)

- [ ] Language pack (3.4), `Prose()` rules for target-language fields, optional `speechSynthesis` for the target language.
- [ ] Profile "subjects in progress".
- [ ] Per-subject crews (if wanted). Heatmap subject filter.

### Summary table

| Phase | Risk | Effort | Learner-visible result |
|---|---|---|---|
| 0 | very low | 0.5 d | none |
| 1 | low | 2 to 3 d | `/ka/linux` alias |
| 2 | medium | 4 to 5 d | none (Git built in the background) |
| 3 | medium | 3 to 4 d | multi-subject site, new name, Git live |
| 4 | medium | 3 d | math (or other answer subjects) can be built |
| 5 | high | 1.5 to 2 wk | SQL, Python, JS live |
| 6 | high | ~1 wk | languages, extras |

---

## 9. Open questions for the owner

1. **Name:** "Workshop / სახელოსნო", or another option from 5.4? A new logo, or keep the bash face?
2. **First subjects and order:** Git first (runs in today's VM, no new runtime), then SQL, Python, JS? Or a different order?
3. **Python runtime:** the VM (`python3` 3.9 is there now, but needs JSPI browsers and the 144 MB image) or Pyodide (all browsers, Python 3.12+, about 2 weeks more work)? Recommended: Pyodide.
4. **Cross-subject prereqs:** may a Git course require the Linux course "Shell basics"? (Recommended: yes, shown as "recommended first".)
5. **Budget:** keep one global $1/day split by weights, or give each subject its own budget? Raise the total?
6. **Hub:** while only Linux is live, keep today's home (single-subject mode)? How many subjects should be shown as "coming soon", if any?
7. **URLs:** `/ka/python` (nicer, reserved words) or `/ka/s/python` (safer)?
8. **Crew:** keep the command characters Linux-only, or make crews for other subjects (Python built-ins, SQL keywords)?
9. **Streaks:** one global streak for all subjects (recommended), or per subject?
10. **Old certificates:** show "Linux Workshop" as the issuer on certificates issued before the rename (recommended)?
11. **Math:** do we need formulas (KaTeX adds about 300 KB)? Georgian math words: does the AI glossary need a seed list from you?
12. **Languages:** which language pairs (English for Georgian speakers? German?) and is typed-answer-only OK for v1?
13. **Profile field "favourite command":** keep it for Linux learners or make it generic?
