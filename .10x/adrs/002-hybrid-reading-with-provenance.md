# ADR-002: Reading pipeline = native text, then Document Intelligence, then Go matcher, optional model, user confirms
**Status:** Proposed | **Date:** 2026-12-28 | **Feature:** biomarkly-rewrite | **Author:** 10x-Team

## Context
Old regex reader got 2 of 14 values. The product promise is "every value linked to its place on the page", so every value needs page + box, source and checks.

## Decision
Order as the owner specified: (1) native PDF words with boxes; (2) Azure Document Intelligence Layout/Read for tables and scans/photos (S0, free F0 only reads 2 pages); (3) deterministic Go code for table rows, test names (LOINC catalog), units, lab-printed ranges, flags and consistency checks; (4) optional model as a second reader whose output is only a candidate that must pass step 3; (5) user confirms every value before any explanation. Observation record stores source, page, box, confidence, lab range text, lab flag, our flag, check results.

## Alternatives Considered
| Alternative | Pros | Cons | Why Not |
|---|---|---|---|
| Send everything to a vision LLM | simplest | no boxes, can invent, hard to test | breaks "you can check it" |
| Document Intelligence only | one path | cost on every page, loses free native text | wasteful; kept as fallback if S1 fails |
| Custom-trained table model | accurate on one lab | needs data, time | no data yet |

## Consequences
+ Deterministic, unit-testable core; same checks for every source; scoreboard per path.
- Catalog (names, aliases, units, ranges) is hand-built and must grow; unknown tests are shown as "unmatched", never guessed.
- Poppler as a child process needs timeouts and a sandbox.

## Risks
Layout variety across labs. Mitigation: public test set, per-layout scores, user confirm gate.

## Dependencies
S1 (native boxes), S2 (Document Intelligence). Constrains ADR-003.
