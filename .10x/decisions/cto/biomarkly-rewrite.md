# CTO: biomarkly-rewrite (PROPOSED)
- **Build, not buy.** Chat assistants read reports; none give per-value page links, lab ranges, consistency checks, a public score. That is the product.
- **Positioning:** "a report you can check". Never "medical grade". No disease prediction, no conditions field.
- **Tech direction:** Go, Azure Container Apps, Postgres + Blob, Document Intelligence S0, optional CPU model. See ADR-001..005.
- **Honest risk:** a chat model may match our reading. Then the value is the checking experience. We publish the score either way.
- **Cost guard:** credit expires after 30 days; spending limit stays on; own daily caps.
- **Old site:** keep April version up; tag after owner OK.
