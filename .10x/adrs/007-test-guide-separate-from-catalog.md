# ADR-007: The test guide is its own package, not more catalog rows

**Status:** Accepted  **Date:** 2026-12-31  **Feature:** test-guide

## Context
The owner wants every test explained (what it is, what moves it, what to do), written for India, with an About button per result.

## Decision
- `internal/know` holds 211 entries as plain text (`guide1.txt`, `guide2.txt`), parsed at start-up. Blood and urine names are looked up separately.
- The catalog keeps only tests whose units we convert and check. A test known only to the guide keeps the lab's own range and unit.
- Word results ("Negative", "1-2", "1:80", "2+") are observations with `text`, compared with what the lab printed as expected. New flag: `differs`.
- Reasons and tips are looked up when results are shown, never stored, so older reports get them too. They are only served after confirmation.
- Content rule: common reasons may be named in general. The text never says the reader has one, gives no doses and makes no prediction.

## Alternative considered
Adding ~150 tests to the catalog: rejected, because a catalog test with an unknown unit loses its range check.

## Consequences
The text needs a doctor's review. It was written from MedlinePlus, ICMR-NIN (2011 manual), RSSDI, the Cardiological Society of India and general medical knowledge; not every India note has its own source link.
