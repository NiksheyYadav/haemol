# QA: biomarkly-rewrite (PROPOSED strategy)
Gates: (1) extraction scoreboard on public set, no regression; (2) cross-account authz suite, 100% 404; (3) range parser and unit tests (property tests); (4) consistency-check tests; (5) contract tests with recorded Document Intelligence output; (6) e2e on the live app with owner's own report; (7) accessibility pass on confirm screen; (8) text review of every template by the owner (health wording).
First acceptance test: the old 14-value case (old code got 2), as a synthetic report.
Private data: owner's real report + answers only in `samples/private/` (git-ignored).
