# ADR-004: Owner on every row, owner in every query, 404 on mismatch
**Status:** Proposed | **Date:** 2026-12-28 | **Feature:** biomarkly-rewrite | **Author:** 10x-Team (Security + Architect)

## Context
Old API: every report, analysis, audio and file route took an id and nothing else; `Report.user_id` nullable and never set; wildcard CORS.

## Decision
`owner_id NOT NULL` on every table. The `store` package exposes no function without `ownerID`; SQL always `WHERE id=$1 AND owner_id=$2`. Mismatch returns 404. Random 128-bit ids. Files private; short-lived signed links after owner check. Sign-in by Google OIDC, open to any Google account (owner's answer to Q1, 2026-12-28; no allowlist, no invite codes). Because strangers can sign up: per-account and global daily caps, sign-up rate limit, kill switch, 7-day default retention, privacy notice before first upload (spec section 7b). Secure cookie sessions, CSRF on writes, same-origin only. Release gate: cross-account test hits every route; a test lists all registered routes and fails if one lacks an owner-checked handler.

## Alternatives Considered
| Alternative | Pros | Cons | Why Not |
|---|---|---|---|
| Postgres row-level security | enforced in DB | needs per-request role/settings, more setup | add later as second layer |
| Check in handlers only | simple | easy to forget (the old bug) | repeats the bug |
| Email allowlist or invite codes | keeps strangers out | owner chose open sign-in | not wanted |
| Anonymous links with secret ids | no sign-in | link leak = data leak | health data |
| Entra External ID | Azure native | heavier setup | overkill for week 1 |

## Consequences
+ Forgetting the check becomes a compile error. - Slightly more verbose store API.

## Risks
Google OAuth client is owner's key to create. Session theft: short TTL, rotate on login. Open sign-up means cost abuse and stranger health data: caps, kill switch, retention, DPDP review before public launch.

## Dependencies
ADR-005 (schema).
