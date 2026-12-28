# ADR-003: Models are optional, bounded helpers; explanations come from reviewed templates
**Status:** Proposed | **Date:** 2026-12-28 | **Feature:** biomarkly-rewrite | **Author:** 10x-Team

## Context
No GPU quota on the free trial, so CPU through llama.cpp. PaddleOCR-VL 0.9B is a reader, not a writer. Product must not predict disease.

## Decision
Split roles. Reader (optional, PaddleOCR-VL if spike S3 passes) proposes rows from page images as strict JSON; rows are candidates. Writer (optional, small text model chosen in S3) may only reword reviewed templates; output is rejected if it adds any number or test not in the confirmed set; fallback is the template text. Names, DOB, lab ids are masked before any model call. Model runs in its own scale-to-zero Container App, internal ingress. Model files are fetched at cloud build time, never on the owner's laptop.

## Alternatives Considered
| Alternative | Pros | Cons | Why Not |
|---|---|---|---|
| One model for everything | fewer parts | reader cannot write; writer free to invent | unsafe, unverifiable |
| Free-form LLM explanations | fluent | hallucination risk on health text | against "report you can check" |
| Hosted LLM API | quality, no CPU limits | health data to a third party, cost, key | privacy and credit |

## Consequences
+ Works with models off. Explanations are reviewable text. Prompt injection from PDF text cannot reach the writer (it never sees raw page text).
- Template library is work; tone less fluent.

## Risks
CPU too slow (spike S3). Mitigation: drop the model from week 1; nothing else changes.

## Dependencies
ADR-001, ADR-002.
