# AGENTS.md — writing-manuals

## Mission & Scope
- Single responsibility: compile Markdown chapters and screenshots into plain-text-look Word manuals and PDFs via `wumanual`.
- Core deliverables: `wumanual` Go CLI (`src/`), `SKILL.md`, `reference/`, `templates/`, bilingual docs, and `actflow` diagrams.
- Source of truth: modify OOXML/Word COM/blank-page checks in `src/` and authoring rules in `SKILL.md`; keep `evals/eval-record.json` current.

## Non-Goals (Out of Scope)
- Do not typeset academic theses (use `writing-thesis`) or capture frontend UI screenshots (use `capturing-journeys`).
- Do not act as a generic `.docx`-to-`.pdf` converter outside the structured `docs/manual/` pipeline.
- Move pipeline details and template specs to `reference/` or `templates/` instead of bloating `SKILL.md`.

## Engineering & Hygiene Red Lines
- Run `go vet ./...` and `go test -race -count=1 ./...` in `src/` before pushing.
- Run `skill-lint check . --profile oss-skill --git-log --strict` (zero Emoji, zero PII, zero `Co-Authored-By`).
- Never push binaries or machine-local paths; keep `SKILL.md` concise and `PATH`-based.
