# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Users
- Core: Georgian speakers new to Linux, learning for a job or studies. They read step by step, often after work, and need to feel safe trying commands.
- The path keeps going to admin level (Red Hat style system work, the RHCSA range), so the same learner later wants speed, drills and clear progress.
- English speakers use the same site in English.

## Product Purpose
A Linux course site where an AI writes every course and the learner practises in a real Rocky Linux 9 that runs inside the browser. Success: the learner always knows what to do next, does it in the real terminal, and the checker confirms it.

## Positioning
The lab is a real Rocky Linux 9 machine in the tab (Linux compiled to WebAssembly), named after the learner (`[name@rocky9 ~]$`), and every exercise is checked inside it. Courses form one connected path written by an AI that remembers what earlier days taught.

## Operating Context
- One topic a day. Each day has three steps: Learn (reading with runnable examples), Practice (exercises checked in the lab), Quiz.
- The lab boots in the browser (Chrome 137+, Firefox 153+, Safari 27+). Boot takes seconds; files persist in the browser.
- A placement test walks the path and starts the learner at the first course they fail.
- Signed-out learners keep progress in the browser; signed-in learners (GitHub or Google) keep it on the server. Certificates at course end.
- Admin side: autopilot, course and lesson editors, jobs. Admin is a separate Operate surface.

## Capabilities and Constraints
- Two languages: Georgian (default, informal "შენ") and English. Commands, code and output always stay in English. Every UI string exists in both.
- Courses, days, quizzes and placement banks are AI-written data in Postgres. A redesign must render every existing course, day and workbook without data changes.
- No internet inside the lab. No systemd. Some topics are "concept" days without lab work.
- The server has 2 GiB and 1 CPU; heavy work belongs in the browser.

## Brand Commitments
- Name: "Linux Workshop" / "Linux-ის სახელოსნო".
- Dark, terminal and workshop personality. Never a generic course template.
- Writing everywhere: plain, short, simple words. No em dashes or en dashes.
- The lab feels like the learner's own machine: their username, the RHEL prompt, a greeting.
- The current amber accent and layout are a draft and may be replaced (owner, 2026-12-05).

## Evidence on Hand
- Real AI-written courses in production: "First Steps at the Linux Prompt" (5 days), "Copying, Moving and Removing Files" (6 days).
- Logo: `static/brand/logo-512.png`.
- No learner counts, testimonials or outcomes exist. Do not invent them.

## Product Principles
1. The terminal is the lesson. Reading should always lead into doing, in the real machine, in one move.
2. Always show the next step. A learner should never wonder where to go.
3. Beginner first, admin-ready: calm and clear at the start, fast and keyboard-friendly for those who grow.
4. Honest machine: show what really ran and what the checker really saw.
5. Two languages are equal citizens.

## Accessibility & Inclusion
- Georgian script must render well at every size (Mkhedruli needs its own face and line height).
- Keyboard use everywhere; respect reduced motion.
