# ADR-005: Azure Postgres Flexible Server + private Blob Storage
**Status:** Proposed | **Date:** 2026-12-28 | **Feature:** biomarkly-rewrite | **Author:** 10x-Team (DBA + Architect)

## Context
Need relational data (reports, observations, audit), files, jobs, no Redis. Data must stay inside Azure and be deletable.

## Decision
Postgres Flexible Server (smallest burstable, price checked in S4) via pgx, versioned SQL migrations run explicitly at deploy (not at import). Blob container private, per-owner prefix, lifecycle delete. Job table with `FOR UPDATE SKIP LOCKED`. Managed identity for Blob and Document Intelligence where supported; Postgres password as a Container Apps secret.

## Alternatives Considered
| Alternative | Pros | Cons | Why Not |
|---|---|---|---|
| SQLite on Azure Files | no server | SMB locking risk, single writer | risky for a live app |
| Cosmos DB | free tier | wrong shape for relational checks | no |
| External Neon/Supabase | easy | data leaves Azure | privacy story |

## Consequences
+ Real backups, familiar. - Always-on cost; credit pays it.

## Risks
Free-offer terms unverified (S4). Mitigation: show estimate before creating.

## Dependencies
ADR-004.
