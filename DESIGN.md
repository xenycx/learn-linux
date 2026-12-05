---
name: Linux Workshop
description: Command Crew. Every Linux command is a character you meet, then put to work in a real terminal.
colors:
  ground: "#0e0e12"
  sunk: "#0a0a0d"
  raised: "#17171d"
  raised-2: "#1e1e26"
  rule: "#26262f"
  rule-2: "#34343f"
  text: "#ecebf2"
  quiet: "#a3a2b3"
  faint: "#7d7c8e"
  ok: "#5ee08a"
  bad: "#ff6b6b"
  files: "#3dd6c6"
  text-family: "#ff6fae"
  nav: "#ffb547"
  system: "#a98bff"
  users: "#ff8a4c"
  network: "#5aa8ff"
  help: "#c6f36b"
typography:
  display:
    fontFamily: "Noto Sans, Noto Sans Georgian, system-ui, sans-serif"
    fontSize: "clamp(2.8rem, 1.5rem + 5vw, 5.6rem)"
    fontWeight: 800
    lineHeight: 0.95
    letterSpacing: "-0.02em"
    fontVariation: "'wdth' 75"
  headline:
    fontFamily: "Noto Sans, Noto Sans Georgian, system-ui, sans-serif"
    fontSize: "clamp(2rem, 1.2rem + 2.6vw, 3.4rem)"
    fontWeight: 800
    lineHeight: 1.05
    letterSpacing: "-0.01em"
    fontVariation: "'wdth' 75"
  title:
    fontFamily: "Noto Sans, Noto Sans Georgian, system-ui, sans-serif"
    fontSize: "1.35rem"
    fontWeight: 800
    lineHeight: 1.05
    letterSpacing: "-0.01em"
    fontVariation: "'wdth' 75"
  body:
    fontFamily: "Noto Sans, Noto Sans Georgian, system-ui, sans-serif"
    fontSize: "1rem"
    fontWeight: 400
    lineHeight: 1.6
  label:
    fontFamily: "Noto Sans, Noto Sans Georgian, system-ui, sans-serif"
    fontSize: "0.92rem"
    fontWeight: 600
    lineHeight: 1
  plate:
    fontFamily: "JetBrains Mono, ui-monospace, Menlo, monospace"
    fontSize: "1.05rem"
    fontWeight: 800
    lineHeight: 1.1
  code:
    fontFamily: "JetBrains Mono, ui-monospace, Menlo, monospace"
    fontSize: "0.88em"
    fontWeight: 400
    lineHeight: 1.5
rounded:
  ctl: "6px"
  cell: "10px"
  sheet: "14px"
  case: "18px"
  pill: "999px"
spacing:
  xs: "0.5rem"
  sm: "0.75rem"
  md: "1rem"
  step: "1.6rem"
  section: "3rem"
  gutter: "clamp(1.25rem, 4vw, 3rem)"
  bar: "56px"
components:
  button:
    backgroundColor: "{colors.raised-2}"
    textColor: "{colors.text}"
    typography: "{typography.label}"
    rounded: "{rounded.ctl}"
    padding: "0 1rem"
    height: "40px"
  button-go:
    backgroundColor: "{colors.nav}"
    textColor: "{colors.ground}"
    typography: "{typography.label}"
    rounded: "{rounded.ctl}"
    padding: "0 1rem"
    height: "40px"
  button-plain:
    backgroundColor: "transparent"
    textColor: "{colors.quiet}"
    rounded: "{rounded.ctl}"
  button-big:
    height: "48px"
    padding: "0 1.35rem"
  button-small:
    height: "32px"
    padding: "0 0.7rem"
  member-card:
    backgroundColor: "{colors.raised}"
    textColor: "{colors.quiet}"
    rounded: "{rounded.cell}"
    padding: "0.7rem 0.9rem 0.7rem 0.7rem"
    width: "250px"
  chip:
    backgroundColor: "{colors.raised}"
    textColor: "{colors.text}"
    rounded: "{rounded.pill}"
    padding: "0.05rem 0.45rem 0.05rem 0.2rem"
  example:
    backgroundColor: "{colors.raised}"
    rounded: "{rounded.cell}"
  example-output:
    backgroundColor: "{colors.sunk}"
    typography: "{typography.code}"
    padding: "0.8rem 1rem"
  exercise:
    backgroundColor: "{colors.raised}"
    rounded: "{rounded.cell}"
    padding: "1.25rem 1.25rem 1.1rem"
  quiz-option:
    backgroundColor: "{colors.raised-2}"
    textColor: "{colors.text}"
    rounded: "{rounded.ctl}"
    padding: "0.75rem 0.9rem"
  tab:
    textColor: "{colors.quiet}"
    rounded: "{rounded.ctl}"
    padding: "0.55rem 0.9rem"
  tab-selected:
    backgroundColor: "{colors.raised-2}"
    textColor: "{colors.text}"
  dock:
    backgroundColor: "{colors.sunk}"
    textColor: "{colors.quiet}"
  toast:
    backgroundColor: "{colors.raised-2}"
    textColor: "{colors.text}"
    rounded: "{rounded.pill}"
    padding: "0.6rem 1rem 0.6rem 0.6rem"
  path-pin:
    backgroundColor: "{colors.ground}"
    textColor: "{colors.quiet}"
    rounded: "{rounded.pill}"
    size: "44px"
---

# Design System: Linux Workshop

## Overview

**Creative North Star: "The Command Crew"**

Commands are a crew you get to know. Every Linux command is a character with a face drawn from its name, a family ribbon colour, a birth year and one line of personality. Lessons introduce the crew, practice puts them to work in the real terminal, the profile is the roster you have met. The shell around them is dark and quiet so the crew and the terminal carry all the colour.

Density is that of a working tool: one lesson column at reading width beside a live terminal. Colour is never decoration on its own. It names a command family, marks a status (green passed, red wrong), or points at the next step (amber). Two languages are equal: Georgian (default) and English share every component, Georgian gets its own face and looser line height, commands and output stay English.

**Open issue (owner, 2026-12-05).** The owner said the faces are "too cute" and the look is "decent" but too close to the old site. This direction is accepted for now and will be revised. Treat the face drawing style (rounded bodies, toppers, bow ties, winks) as **provisional**. Durable: the crew idea itself, one colour per family, the dark quiet shell, the terminal dock. Do not build new surfaces that lean harder on cuteness.

**Key Characteristics:**
- Dark tonal shell (ground, raised, raised-2, sunk), hairline rules, almost no shadow.
- Seven saturated family ribbons; amber (nav) doubles as the brand accent.
- Headings in Noto Sans at 75% width, heavy. Mono only for commands, code, output and data.
- Every command in the UI is a face plus a mono name; unmet commands are grey.
- One page per day: Learn, Practice, Quiz as client side steps beside a sticky terminal.

## Colors

A near black violet shell with seven candy bright family ribbons on top.

### Primary
- **Workshop Amber** (nav): the brand accent and the navigation family. Primary buttons ("go"), the selected tab underline, focus ring, selection tint, the "next" path stop, the username in the prompt, "next for you" tags.

### Family ribbons
Each command family owns exactly one ribbon. It colours that command's face, name plate, chip border, example prompt `$`, flag pills and the lit card state.
- **Files Teal** (files): touch, mkdir, cp, mv, rm, chmod, tar, mount.
- **Text Pink** (text-family, CSS `--textc`): cat, echo, less, grep and friends.
- **Workshop Amber** (nav): pwd, cd, ls, find, which.
- **System Violet** (system): processes, disks, services, and every unknown command.
- **Users Orange** (users): accounts, groups, sudo.
- **Network Blue** (network): ip, ssh, curl.
- **Help Lime** (help): man, help, clear. Also tints the hints list.

### Status
- **Passed Green** (ok): passed exercises, right quiz answers, done path stops and days, progress meters, ready lab dot.
- **Wrong Red** (bad): wrong quiz answers, failed checks, lab error dot. Failed check text uses a lighter red tint for reading.

### Neutral
- **Ground** (ground): page background, also the keyline ink of every face and the text colour on filled buttons.
- **Sunk** (sunk): terminal dock, example output, code blocks. Deeper than ground means "machine".
- **Raised** (raised): cards: member, example, exercise, quiz, finish.
- **Raised 2** (raised-2): controls: buttons, quiz options, selected tab, toast, inline code.
- **Rule / Rule 2** (rule, rule-2): hairlines and card borders; rule-2 for control borders and kbd.
- **Text** (text), **Quiet** (quiet) for secondary copy and summaries, **Faint** (faint) for meta, years, footers.

### Named Rules
**The One Ribbon Rule.** A command always wears its family colour, everywhere, and nothing else wears it as a fill. Tints are made with `color-mix(in oklab, ribbon N%, surface)`, never new hex values.

**The Quiet Shell Rule.** Surfaces are neutral. Colour on a surface is a tint at 5% to 16% of a ribbon or status, never a solid ribbon panel.

**The Status Is Green and Red Rule.** Passed and wrong use ok and bad only. Ribbons never signal success or failure.

## Typography

**Display Font:** Noto Sans variable at 75% width, weight 800 (with Noto Sans Georgian, system-ui)
**Body Font:** Noto Sans, Georgian text in Noto Sans Georgian (variable, self hosted)
**Label/Mono Font:** JetBrains Mono variable, ligatures off

**Character:** A condensed heavy sans gives headings a stamped, name plate feel; the mono is the voice of the machine and of the crew's names.

### Hierarchy
- **Display** (800, clamp(2.8rem, 1.5rem + 5vw, 5.6rem), 0.95): home hero only. Georgian: clamp(2.3rem, 1.3rem + 3.8vw, 4.4rem), line height 1.1.
- **Headline** (800, clamp(2rem, 1.2rem + 2.6vw, 3.4rem), 1.05): day title. Course title runs larger, clamp(2.4rem, 1.4rem + 3.4vw, 4.4rem). Path heading clamp(1.7rem, 1.2rem + 1.4vw, 2.4rem).
- **Title** (800, 1.2rem to 1.8rem, 1.05): prose h2/h3 (1.35rem), exercise title (1.2rem), finish (1.6rem), path stop (clamp up to 1.8rem).
- **Body** (400, 1rem, 1.6; Georgian 1.7): lesson prose at 68ch max, exercise task 66ch, summaries 62ch at 1.06rem in quiet.
- **Label** (600, 0.92rem, 1): buttons, tabs, lang switch (0.78rem). Sentence case, no tracking.
- **Plate** (mono 800, 1.05rem): a crew member's name on its card, in the ribbon colour.
- **Code** (mono, 0.88em; Georgian pages 0.84em): inline code, commands, output (0.84rem, line height 1.5), counters, years.

### Named Rules
**The Mono Means Machine Rule.** JetBrains Mono is only for commands, code, terminal output, flags, counters and data (years, scores, question numbers). Never for headings, labels or prose.

**The Georgian Equal Rule.** Under `:lang(ka)` headings drop letter spacing to 0 and open line height to 1.2, body opens to 1.7, code shrinks to 0.84em. Every new type role needs a Georgian check at its largest and smallest size.

## Layout

- **Top bar:** sticky, 56px, translucent ground with blur, hairline bottom. Brand (bash face + name), breadcrumbs, spacer, language switch (ქარ / EN), user or Sign in.
- **Gutters:** clamp(1.25rem, 4vw, 3rem) on every page; wide pages cap at 1200px (course, profile) or 1320px (home).
- **Home:** two column hero (text 1.05fr, shelf 1fr): headline, lead at 46ch, one go button to the next course, placement button. Right: the shelf, an 8 column display case of up to 32 faces with mono names. Below: the path, a numbered list of stops (pin, title, summary, facts, cast of faces, progress meter and button on the right). The next stop's pin rings in amber, done pins fill green.
- **Course:** header grid (title, summary, facts left; meter and go button right, bottom aligned), then the crew lineup, then the day list (big condensed day number, title, minutes and faces, state on the right), then before/after course links in two boxes.
- **Day:** grid of lesson (1fr) and dock (minmax(420px, 42%)). Lesson column max 760px, padding 2.5rem top, 6rem bottom. Order: title, meta row, summary, crew lineup (horizontal scroll snap, 250px cards), sticky step tabs under the bar, the step, then the next step bar and the finish card.
- **Rhythm:** children of a step stack 1.6rem apart; section breaks (next step, finish) take 3rem with a hairline.

### Responsive
- **Under 1080px:** day becomes one column. The dock becomes a **bottom sheet**: fixed, 62dvh tall, 14px top corners, only its 52px head showing; tapping the head or the toggle slides it up. Opening Practice opens it. The dock crew strip hides. Hero and course header stack.
- **Under 680px:** brand name, course crumb and user name hide; tabs scroll sideways without icons or key hints; shelf drops to 6 columns; path stops move the side block under the text; lineup cards shrink to 220px.
- **Print:** only the certificate prints, on white, faces keep colour.

## Elevation & Depth

Flat and tonal. Depth comes from four surface steps (sunk below ground, raised and raised-2 above) and 1px rules. Shadows appear only on things that float or respond.

### Shadow Vocabulary
- **Lit glow** (`0 8px 28px -14px` ribbon at 70%): a crew card that was just met.
- **Toast lift** (`0 18px 40px -16px rgb(0 0 0 / 0.7)`): the met toast.
- **Sheet lift** (`0 -20px 50px -20px rgb(0 0 0 / 0.8)`): the dock as a bottom sheet.
- **Halo rings** (`0 0 0 3px` or `5px`, colour at 16% to 22%): ready lab dot, next path stop.

### Named Rules
**The Flat Until It Moves Rule.** Cards rest flat with a hairline border. A shadow means floating (toast, sheet) or a fresh state (lit card). No resting drop shadows, no hard offset shadows.

## Shapes

Soft, small radii. Controls 6px, cells and cards 10px, the bottom sheet 14px top corners, display cases (shelf, certificate) 18px, pills and chips fully round. Path pins and avatars are circles. Borders are 1px hairlines; the only 2px strokes are the selected tab underline, path pins and kbd bottoms. Faces sit on a 64 unit grid with a 3 unit ground coloured keyline.

## Components

### Buttons
Solid and calm; the go variant is the one loud thing on a screen.
- **Shape:** 6px radius, 40px tall (big 48px, small 32px), label type, icon gap 0.45em.
- **Default:** raised-2 with rule-2 border. Hover tints border (60%) and fill (10%) toward the button's `--c`, which is amber unless set.
- **Go:** filled with `--c`, ground text; hover mixes 14% white. Check buttons set `--c` to ok; Run buttons set it to the command's ribbon.
- **Plain:** transparent, quiet text; hover raised-2 and text.
- **Active:** 1px press down. **Disabled:** 50% opacity, not-allowed cursor. Buttons may hold a kbd hint.

### Chips (command chips)
- **Style:** inline pill inside prose: 18px face, mono name tinted toward the ribbon, border ribbon 35%, fill ribbon 9%.
- **State:** hover fills to 16% with a full ribbon border. Click types the command into the terminal (does not run it).

### Crew card (member)
Collectible packaging: face on the left (46px), name plate in the ribbon colour, one line bio in quiet, year top right in faint mono.
- **Unmet:** face grey (`grayscale(1) brightness(0.55)`), plate quiet.
- **Lit:** border ribbon 55%, fill ribbon 8%, lit glow; the face hops once.

### Cards / Containers
- **Corner Style:** 10px. **Background:** raised. **Border:** 1px rule. **Shadow:** none at rest.
- **Example:** command row (34px face, mono command with a ribbon `$`, small Run button), then real output on sunk (max 320px, scrolls), then the explanation in quiet.
- **Flags table:** header row with face and command on raised, rows of ribbon tinted mono flag pills with meaning and a faint mnemonic.
- **Try box:** amber tint 7% fill, 30% border, icon plus prose. Also used for concept day notes.
- **Exercise:** number tile (30px, 8px radius, mono), title, crew faces overlapped right; task, hidden hints (help tint), actions (Check go in green, Hint, Reset plain on the right), result line in mono. **Passed:** green border 40%, fill 5%, number tile filled green. **Challenge:** number tile shows a spark in amber.
- **Quiz question:** 1.5rem padding, mono question counter, options as full width buttons with a letter key tile. **Right:** green border and filled key. **Wrong:** red border and filled key. Hover border amber. Explanation appears under a hairline.
- **Finish:** raised card with heading, today's faces at 36px, and the next actions in big buttons; green border when done.

### Navigation
- **Step tabs:** sticky under the bar on ground with a hairline. Quiet text; hover raised; selected raised-2 with a 2px amber underline. Counters are mono pills (green when all passed). Key hint at the right.
- **Language switch:** a 6px segmented pair, selected segment raised-2.
- **Breadcrumbs:** quiet, rule-2 separators, ellipsis on overflow.

### Terminal dock (signature)
Sunk column, sticky full height. Head (44px, mono): status dot (faint, amber blinking while busy, green ringed when ready, red on error), the prompt `[name@rocky9 ~]$` with the name in amber, state text, reset. Body: xterm. While booting, a parade of up to four of today's faces bobs in turn with a mono progress line. Foot: the crew strip, faces of commands used this session (click scrolls to the card).

### Coins and shop
- **Coin chip:** pill in the bar, amber coin icon, mono count. Opens a popover with the balance, today's gain and the last changes. When coins come in, a small amber "+n" floats up from the chip (colour pulse only under reduced motion).
- **Shop:** purse card (amber tint 6%), offer rows (icon tile, text, price button), look cards (preview on sunk, foot with name and Use or price). A worn look has a green border. Hot offers (rescue, repair) use the amber tint.
- **Frames:** a bought family colour ring around the avatar (`0 0 0 2px ground, 0 0 0 4.5px ribbon`). The ring is the only place a ribbon frames a person.

### Sidebars, popovers, dialogs
- **Sidebars:** account and admin pages have a sticky left sidebar (228px and 216px) that folds to an icon rail. The current item gets raised-2, an amber icon and a 2px amber bar on the left. Under 900px it becomes a sticky horizontal tab strip with the bar at the bottom.
- **Bar popovers:** raised, rule-2 border, 12px radius, fixed under the bar, fade and 6px drop in. One open at a time.
- **Confirm dialog:** raised, 14px radius, condensed heavy title, quiet body, plain Cancel and go Yes. Destructive asks paint the go button red.

### Met toast
A pill at bottom center with the new member's face and "met **name**" in its ribbon colour, ribbon border. Slides up 20px and fades in, stays 2.6s.

### Path stop
44px circle pin with the course number (condensed heavy). Done: filled green with a check. Next: amber ring with a 5px amber halo, plus an amber "Start here" / "Next for you" tag.

### Motion
- **Easing:** `--ease` cubic-bezier(0.16, 1, 0.3, 1) for everything; `--spring` is defined for overshoot but unused so far.
- **Durations:** hover 0.2s, card state 0.4s to 0.5s, step rise 0.45s (from 6px down, 0.4 opacity), sheet 0.45s, meter 0.6s.
- **Hop:** 0.7s squash and stretch from the face's base. Fires when a member is met, an exercise passes (its faces), the day finishes (finish faces), and on shelf hover.
- **Step switch:** View Transitions API when available, plain swap otherwise.
- **Reduced motion:** all animation off, transitions near zero, no view transition, scrolls jump. The met moment still happens as colour only (grey to lit, toast appears).

## Crew system

- **Adding a command:** add one catalog entry in `internal/crew/catalog.go`: `m(name, family, year, en line, ka line)`. Year is 0 when not sure. Lines are one short sentence each, plain words, no dashes, the command name stays English in the Georgian line.
- **Families:** files, text, nav, system, users, network, help. A new family needs a ribbon colour in `Families`, the same value as a CSS custom property, a place in `FamilyOrder`, and a contrast check (at least 7:1 on raised).
- **Unknown commands** still get a face and render everywhere, with no bio or year. They go to the system family, except names starting with `user` or `group`, which go to users. Exercise headers skip faces of unknown commands.
- **Faces** are deterministic: an FNV hash of the name picks topper, body, ribbon, eyes and mouth. The same name always draws the same face, so never hand draw or store faces. Drawing style is provisional (see Overview).
- **Met:** a command is met when the learner runs it or passes an exercise that uses it. Stored in the browser (`ll-crew-v1`). Unmet faces are grey on every page.

## Accessibility

- **Focus:** 2px amber outline, 2px offset, 4px radius, on every focusable element.
- **Contrast on ground:** text 16:1, quiet 7.7:1, faint 4.7:1, every ribbon and status above 6.9:1, ground text on amber or green above 10:1.
- **Faint is for ground and sunk.** On raised it drops to 4.4:1 and on raised-2 to 4.1:1, below AA for small text.
- **Keyboard:** 1, 2, 3 switch steps; A to F pick a quiz answer, Enter goes on. Tabs use tab roles and aria-selected; results and the toast are polite live regions.
- **Faces are decorative** (aria-hidden); the command name is always shown as text next to them.
- **Reduced motion:** see Motion. Colour change carries every state alone.

## Do's and Don'ts

### Do:
- **Do** show a command as its face plus its mono name, in its family ribbon, every time it appears.
- **Do** make tints with color-mix toward a surface (5% to 16% fill, 30% to 60% border).
- **Do** keep one go button per view as the next step, and end every step with a next step bar.
- **Do** put real output under every example and let chips type into the terminal.
- **Do** keep prose at 66 to 68ch and test every new string in Georgian at its longest.
- **Do** use the four surface steps and 1px rules for depth.

### Don't:
- **Don't** put eyebrow or kicker labels above headings.
- **Don't** use gradient text.
- **Don't** use a thick coloured border-left as an accent on cards, notes or alerts.
- **Don't** use monospace for headings, labels or prose; it is only for code, commands and data.
- **Don't** give a ribbon colour any meaning other than its family, and don't use ribbons for pass or fail.
- **Don't** add resting drop shadows or hard offset shadows.
- **Don't** make the crew cuter (more expressions, mascots, stickers) while the face style is under review.
- **Don't** write em dashes or en dashes in UI copy.
