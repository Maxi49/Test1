# AirNotes Engineering Standards

1. **Documentation First — Never Code Blindly**:
   - Always check current official documentation before adopting or calling any framework, library, or middleware API (e.g., Fiber v3, GORM v2 + postgres driver, JWT middleware, validator, MapLibre GL, ShadCN, RareUI). Never rely solely on memory.
2. **Avoid Reinventing the Wheel (Pragmatic Reuse)**:
   - Prefer proven, well-maintained external libraries and official middlewares over hand-rolling full subsystems.
   - However, evaluate fit and trade-offs: if an external library is inefficient, mismatches requirements, or requires disproportionate boilerplate compared to a small clean custom function (e.g., a 15-line Haversine formula or domain authorization policy), write the focused custom solution.
3. **Code Quality & Refactoring Rules**:
   - Clear separation of responsibilities; no god functions.
   - Meaningful naming and concise comments explaining *why* non-obvious logic exists.
   - No over-engineering.
   - Reuse existing internal functions; only extract a new shared helper when it is genuinely reused in more than one place in the codebase.
4. **Living Documentation — Sync Docs on Every Change Round**:
   - Documentation MUST be updated at the end of every round of code changes so it never drifts from the actual codebase and always remains a trustworthy source of truth for future agents and developers.
   - Specifically keep `README.md` (project status, setup, ports, env vars, commands, architecture, next steps) and `backend/SPEC.md` (and any future frontend specs) 100% synchronized with any contract, schema, config default, or behavioral change before finishing a task.
   - Never rely on outdated docs when a discrepancy is noticed—inspect the actual code and immediately reconcile the documentation.
