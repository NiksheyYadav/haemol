# ADR-001: One Go service plus an optional model service, on Azure Container Apps
**Status:** Proposed | **Date:** 2026-12-28 | **Feature:** biomarkly-rewrite | **Author:** 10x-Team (Architect + Staff Engineer)

## Context
Backend must be Go, run on Azure with the free credit, stay live 1+ week, be light to build. Old stack: FastAPI + Celery + Redis + Vercel + S3, five moving parts, one DNS record away from total failure.

## Decision
One Go binary (API, background jobs from a Postgres table, embedded static UI) as a Container App. A second Container App runs llama.cpp, internal only, scale to zero. Images built in the cloud with `az acr build`. Single api replica at first.

## Alternatives Considered
| Alternative | Pros | Cons | Why Not |
|---|---|---|---|
| Microservices (reader, matcher, explainer) | independent scaling | more cost, more wiring, no need at this size | YAGNI |
| Azure Functions | cheap idle | CPU model + long jobs + PDF tools fit badly | poor fit |
| App Service / AKS | familiar / powerful | always-on cost / heavy ops | not light |
| Keep Next.js on Vercel | already up | second platform, proxy hop was the old failure | one platform is simpler |

## Consequences
+ Few parts, easy to explain and roll back (revisions). Model failure never takes the app down.
- One replica = brief downtime on deploy; in-process rate limits only valid with one replica (move to DB counters before scaling).
- Postgres job table is simpler than a queue but needs `FOR UPDATE SKIP LOCKED` care.

## Risks
Container Apps size limits for the model (unverified, spike S3). Mitigation: app works with model off.

## Dependencies
Region/quota check (S4). Constrains ADR-003 (model size).
