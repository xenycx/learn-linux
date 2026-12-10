---
version: 1
slug: "web-templates-day-html"
primary_target: "web/templates/day.html"
related_targets: ["web/templates/home.html","web/templates/course.html"]
---

Scope: the learner app of Linux Workshop (catalog/path, course, day with Learn, Practice, Quiz, placement, profile), rebuilt in Go templates. Visitor mode: operate (the day page is the core working screen); the catalog leans read.
Audience and job: beginners first (Georgian and English), growing to admin level. Job: read a little, do it in the real lab, get checked, know what is next.
Constraints: dark; amber is the brand accent; Georgian and English equal; plain short words, no em or en dashes; every existing course renders unchanged; the lab VM must survive moving between Learn, Practice and Quiz.

## Direction contract

THESIS: Commands are a crew you get to know. Every Linux command is a character with a face, a birth year and one line of personality; lessons introduce them, practice puts you to work with them, your profile is the roster you have met. Refuses: centered hero plus same-size cards, and the sidebar-lesson-terminal template.

OWN-WORLD: Dark product shell (ground #0e0e12, raised #17171d, rule #26262f, text #ecebf2, quiet text #a3a2b3). Each command family owns one saturated ribbon colour: files #3dd6c6, text #ff6fae, navigation #ffb547, system #a98bff, users #ff8a4c, network #5aa8ff, help #c6f36b. Faces are generated from the command name (deterministic SVG: a rounded body, eyes, mouth, one ribbon), keylined in the ground colour. Reading: Noto Sans (Georgian: Noto Sans Georgian); name plates and headings: Noto Sans at 75% width, heavy; code and terminal: JetBrains Mono. Radius 10px on cells, 6px on controls. Status: green #5ee08a, red #ff6b6b.

STORY: The learner sees the crew of today's lesson, reads with every command clickable into the real terminal, works the exercises with live checks, and meets new crew members as they pass; the profile shows the roster, met and not yet met (grey).

FIRST VIEWPORT: Day page 1440x900. Slim header. Left: the lesson (title with today's crew faces beside it, Learn, Practice, Quiz as tabs with counters, text at 66ch, examples showing real output with Run, inline commands as face chips that type into the terminal). Right 42%: the live terminal, sticky, with a crew strip above it showing the faces of commands used in this session. Primary action: the step button at the end of each step.

FORM: Character goods catalog (pop-culture-shelf-character-goods-catalog), bolder re-roll round 1, chosen by the assistant after the owner said "amaze me". seed:9218da3e0b4233ac. Signature move: a crew member bounces in and its card lights in its ribbon colour when you first use or pass it; grey faces for commands not met yet. Reduced motion: no bounce, colour change only.

FINISH: unreviewed and undocumented is unfinished; this build ends with the finish review, the verdict, DESIGN.md, and every shipping raster carrying its provenance
