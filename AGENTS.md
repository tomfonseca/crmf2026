Consultas com `rg` + leitura de trecho; não gerar grafo do repo.

# Project references

- Architecture, stack and milestone order: read `CRMF — Spec de implementação (fase 1).md` before changing scope or architecture.
- Seller screens, ERP indicator definitions, targets, CMV, store access or Linx Big extraction: read `docs/data/README.md` and the authorized local mapping artifacts before designing queries or behavior. Real ERP evidence stays off the public repository; if it is absent, obtain authorized local access before implementing evidence-dependent rules.
- QG or Dash changes: complete the frontend validation in `docs/runbooks/local-development.md#frontend-validation-qg-and-dash`, including the full Chromium E2E suite, before delivery.
- Local environments and ERP separation: see `README.md` and `docs/runbooks/local-development.md`. Treat current restore progress as runtime state, not a permanent fact in documentation.
