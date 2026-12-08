# Profile looks: banners, backgrounds, links, interests

Goal: learners can make their profile feel like their own, without uploads (no storage, no image moderation).

## What learners get

| Part | What | Free | Shop |
|---|---|---|---|
| Banner | A drawn strip at the top of the profile card (CSS and SVG patterns, terminal style). | `none`, `grid`, `scan` | `circuit`, `topo`, `rain`, `dunes`, `stars` (60 coins each) |
| Accent | The colour that tints the banner, ring and tags. 8 swatches. | all | |
| Background | A quiet pattern behind the whole public profile page. | `none`, `dots` | `blueprint`, `aurora`, `paper` (70 coins each) |
| Links | Up to 5 links (https only). The icon and label come from the site (GitHub, GitLab, LinkedIn, X, Mastodon, YouTube, Codeberg, or the host name). | yes | |
| Interests | Up to 8 chips: pick from a list (servers, security, networking, ...) or type your own (24 letters max). Not only Linux, so they keep working when the site gets more subjects. | yes | |

## Storage (migration `0009_profile_looks`)
- `users.links jsonb default '[]'` : list of `{"url": "..."}`.
- `users.interests text[] default '{}'`.
- `users.accent text default ''` : a swatch key.
- `wallets.banner text default ''`, `wallets.backdrop text default ''` : the worn look, like `frame` and `term`.
- Bought looks go in `owned_items` as `banner-<name>` and `backdrop-<name>`. Free ones need no row.

## Code
- `internal/social/looks.go` : banner, backdrop and accent lists, link cleaning (https, length, host to kind), interest cleaning (preset keys plus filtered custom words).
- `internal/social/shop.go` : new groups `banner` and `backdrop`; `Equip` allows free items without owning.
- `internal/social/profile.go` : load and save links, interests, accent, banner, backdrop.
- `internal/web/social_pages.go` : new settings section `looks` (banner, background, accent) and new rows in `profile` (links, interests).
- Templates: banner strip in `prof-head`, `data-backdrop` on the profile page, links row, interest chips; settings live preview shows banner, accent and chips; shop gets two new sections.
- Strings in both languages; no long dashes (`i18n_test.go` checks).

## Safety
- Links: only `https://`, max 200 characters, at most 5, shown with `rel="me nofollow ugc noopener"`. Links and custom interests go through the word filter; flagged ones are dropped and reported, like the bio.
- Links and interests show only where the bio shows (public profile on, not banned).

## Later
- Banner on the share image (`/og/u/...png`).
- Seasonal or badge-unlocked banners.
