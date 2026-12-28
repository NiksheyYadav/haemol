# ADR-006: Decisions made while building (they change ADR-001..005)
**Status:** Accepted by build (owner asked for "complete and deployed end to end by morning") | **Date:** 2026-12-29 | **Feature:** biomarkly-rewrite | **Author:** 10x-Team

## Context
The owner replaced "design only" with "complete, deployed end to end". Some design choices were not possible or not safe to finish unattended (no Google OAuth client, no Azure sign-in, model speed untested).

## Decisions
| # | Change | Why |
|---|---|---|
| 1 | **Sign-in is email + password (argon2id), open to anyone.** Google sign-in is NOT built. | Owner chose open sign-in. A Google client id/secret does not exist and is the owner's to create. Password sign-up works with no keys. No email verification (no mail service): spam is limited by per-IP and daily sign-up caps and the kill switch. |
| 2 | Files are stored in **Postgres (bytea)**, not Blob Storage. | One fewer Azure resource and key, one transaction for delete, 7-day retention, 10 MB cap. Move to Blob if volume grows. |
| 3 | Reading jobs run **in the api process** (goroutine), not from a job table. | One replica. Simpler. A restart mid-read leaves the report in "reading": the page offers Try again. |
| 4 | **Native PDF words are read in pure Go** (`ledongthuc/pdf`), not poppler. The browser draws pages with pdf.js. | No child process, no cgo, same code on laptop and container. Weak on odd fonts: such pages fall to OCR by the "few words" rule. |
| 5 | Document Intelligence **Read** model (words + polygons), not Layout. Table logic is ours (`internal/words`). | One code path for native and scanned input, cheaper per page. |
| 6 | **No llama.cpp / PaddleOCR-VL / writer model is deployed.** Explanations are reviewed templates only (ADR-003 option A, model off). | Model speed on CPU is unverified (spike S3 not run) and no big downloads were allowed. The product works fully without it, as designed. |
| 7 | Postgres firewall uses the "Allow Azure services" rule (0.0.0.0) + TLS + a 32-character random password. | Container Apps without a VNet has no fixed outbound address. A private network would add cost and setup time. Risk accepted for week 1; fix = VNet + private endpoint. |
| 8 | Container registry uses admin credentials. | Simple and robust from a script; credentials stay inside Azure. |

## Consequences
+ Everything that can be tested without Azure was tested. - Google sign-in, model reader/writer, Blob, VNet are open items.
