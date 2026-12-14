# writing-manuals: Turn Screenshots & User Stories into Delivery-Ready Word Manuals

[![CI](https://github.com/AcaiHi/writing-manuals/actions/workflows/ci.yml/badge.svg)](https://github.com/AcaiHi/writing-manuals/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/AcaiHi/writing-manuals)](https://github.com/AcaiHi/writing-manuals/releases)
[![Go](https://img.shields.io/badge/Go-1.24-00ADD8?logo=go&logoColor=white)](src/go.mod)
[![License: MIT](https://img.shields.io/badge/License-MIT-green.svg)](LICENSE)

[繁體中文](README.md) | **English**

Shipping the software is only half the battle; contracts and handoffs almost always require a **user manual**. Writing the explanation is rarely the bottleneck — **Word formatting** is: inconsistent heading styles, broken auto-TOC page numbers, mismatched figure labels, images pushed to the next page leaving giant empty gaps, and layouts that shatter the moment someone edits a sentence.

This project is both a **zero-dependency Go CLI (`wumanual`)** and an **Agent Skill**. Hand it your screenshots and user stories, and it turns Markdown chapters into a crisp, delivery-ready `.docx` and `.pdf` — complete with strict linting, callout annotation checks, exact Word-measured TOC page numbers, and blank-space detection down to the exact chapter line that needs more explanation.

**Contents**: [What It Does](#what-it-does) · [How It Works](#how-it-works) · [Example: Scheduling System](#example-scheduling-system) · [Evolution & Benchmarks](#evolution--benchmarks) · [Easy Customization](#easy-customization) · [CLI Quick Reference](#cli-quick-reference) · [Installation](#installation) · [FAQ](#faq) · [Changelog](CHANGELOG.md)

---

## What It Does

| What you want to do | Just ask your Agent naturally |
|---|---|
| Write a full close-out manual | "All screenshots are ready — write a delivery-ready Word user manual." |
| Keep a clean, plain-text Word look | "Avoid Word heading styles and auto-TOC; keep justified body text with 2-char indents." |
| Highlight critical rules & upgrade tables | "Enable amber marker underlines for critical warnings and switch to modern three-line tables." |
| Eliminate half-empty pages | "Several pages look half empty — measure blank space and expand the prose." |
| Verify TOC numbers & visuals | "Verify that TOC page numbers match the actual PDF pages and export sample pages." |
| Sync copy after a UI rename | "We renamed a button and re-shot the screen — sync every reference and rebuild." |

No commands to memorize. The Agent creates a progress checklist, confirms the chapter outline and figure plan with you before writing, and runs a blind "naive reader" pass to catch missing steps and unexplained UI elements.

Every generated `.docx` intentionally maintains a **plain-text appearance**: all paragraphs use the `Normal` style without Word heading styles, outline levels, auto-TOC fields, or paragraph borders — so downstream reviewers can edit text freely without breaking the document layout.

---

## How It Works

Starting with `v2.0.0`, the core engine is compiled into a **single zero-dependency Go binary (`wumanual`)**. Static linting and pure-OOXML `.docx` assembly run identically across Windows, macOS, and Linux without Python. On Windows with Microsoft Word, `wumanual` opens a **single persistent Word COM session** to measure real chapter start pages, rebuild the final TOC in milliseconds, verify page stability, and export an embedded-font PDF (no Python or `pywin32` required):

![writing-manuals End-to-End Architecture](docs/diagrams/architecture-en.png)

> Architecture diagram compiled from declarative YAML using the native Go tool `actflow` ([Pure Vector SVG](docs/diagrams/architecture-en.svg) · [YAML Source](docs/diagrams/architecture-en.yaml)).

### Where Materials Come From

Either path works out of the box:

- **Paired with [capturing-journeys](https://github.com/AcaiHi/capturing-journeys)**: Reuse its `USER_STORY.md`, annotated screenshots, and `manifest.json` directly — `wumanual check` natively parses `manifest.json` and matches uppercase image callouts (`A`, `B`) to lowercase inline references (`(a)`, `(b)`).
- **Bring your own materials**: Existing screenshots, rough notes, or a verbal walkthrough work just as well. The Agent inspects your source code when needed so every button label and edge case reflects real behavior.

---

## Example: Scheduling System

Suppose you built a nursing scheduling system and have eight screenshots plus one sentence: *"The ward head nurse logs in, creates the March schedule, reviews leave requests, clicks 'Solve', and views the generated roster."* Tell your Agent: *"Write the user manual."*

It proposes a four-chapter outline and figure plan for approval, drafts each chapter, runs a blind naive-reader review (catching skipped navigation steps), and runs `wumanual blank --verify` to pinpoint exactly which Markdown line precedes each pushed figure. After filling those paragraphs with verified operational details, every body page stays within the 10% blank threshold and every TOC entry matches the PDF page number.

---

## Evolution & Benchmarks

Battle-tested across multiple 60–90 page production manuals and operations handoff guides, every `v2.0.0` change directly fixes real friction harvested from live sessions (see [CHANGELOG.md](CHANGELOG.md)):

| Real-World Friction | `v1.x` Python Pipeline | `v2.0` Go Core (`wumanual`) |
|---|---|---|
| Repeated Word startups slowing blank-fill loops | Launched/closed Word COM 3x per build (12x across 4 loops) | **Single Word COM session** (1 launch for pass1 measure + pass2 verify + PDF export) |
| Locked PDF/Word interrupting edits | Exited with code 2 forcing manual close | Added `--on-locked suffix` safe fallback + **SumatraPDF non-locking hot-reload** workflow |
| Flat tables & missing inline emphasis | Classic grid tables only; no marker highlight | Added `==highlight==` thick bottom marker underline & `tableModern` three-line tables |
| Broken upstream annotation checks & false positives | Ignored `manifest.json`, case-sensitive, flagged `` `a == b` `` | Native `capturing-journeys` `manifest.json` (`A` <-> `(a)`) & quote/code-safe `==` lint |
| Manual hunting for pre-figure paragraphs | Reported page numbers only | `wumanual blank --verify` **maps next-page figures directly to chapter `.md` lines** & verifies TOC |
| Multi-package install friction | Required Python + `python-docx` + `Pillow` + `pywin32` | **Single Go binary** — zero Python deps for `check` and pure-OOXML `.docx` build |

### Go Micro-Benchmarks

Measured on Intel Core i7-14700F, Go 1.24, `windows/amd64` (`go test -run=NONE -bench=Benchmark -benchmem -count=3 ./internal/...`):

| Benchmark | Workload | Latency | Allocations |
|---|---|---:|---:|
| `BenchmarkParseBlocks` | Parse 40 prose paragraphs + 40 Markdown tables | **46.8 us/op** | 37.3 KB / 928 allocs |
| `BenchmarkCheckManual` | Full multi-chapter lint (syntax, spacing, `==`, refs, images) | **513 us/op** (0.51 ms) | 108.5 KB / 1,039 allocs |
| `BenchmarkBuildDOCX` | Assemble 5 chapters + 4 PNGs + modern tables + OOXML ZIP | **1.68 ms/op** | 441 KB / 1,555 allocs |
| `BenchmarkAnalyzeGrayImage` | Scan 50 DPI A4 grayscale page for trail & internal blank gaps | **226 us/op** | 624 B / 4 allocs |

Verified under `go test -race -cover ./...` on both Ubuntu and Windows CI (**73.9%** total statement coverage; `parser` 94.4%, `checker` 86.7%, `config` 85.3%, `ooxml` 82.4%).

---

## Easy Customization

All preferences live in three project-local files — edit and rebuild without touching engine code:

- **`manual.config.json`**: Title, subtitle, organization, author, version date, URL, accent color, fonts, terminology dictionary, and optional check paths.
- **`manual.style.json`**: Font sizes, indents, spacing, page margins, picture outline, `highlightUnderlineColor` (e.g. `"F4B400"`), and `tableModern` (compact three-line tables).
- **`style.md`**: Tone, narrative rules, and scope (user-facing only, no internal deployment details, anonymization policy). Point it to your own prompt, another writing skill, or an existing manual to match.

---

## CLI Quick Reference

Run `wumanual` directly from your project root:

```bash
# 1. Lint chapters, figure numbers, manifest.json callouts, and punctuation (--fix auto-fixes links & parens)
wumanual check --fix

# 2. Build pure-OOXML DOCX + measure real TOC pages & export PDF via single Word COM session
wumanual build

# 3. Avoid lock interruptions while previewing PDFs (writes <title>-draft.docx/.pdf if locked)
wumanual build --on-locked suffix

# 4. Cross-platform zero-dependency DOCX build (skips Word COM, placeholder TOC 00)
wumanual build --no-pdf

# 5. Measure blank space, locate pre-figure .md lines, verify TOC accuracy, and export sample PNGs
wumanual blank --verify --sample-dir ./tmp-samples

# 6. Print version
wumanual version
```

---

## Installation

### Option 1: Prebuilt Binary on `PATH` (Recommended — No Go or Python Required)

1. Download the binary for your OS (Windows / macOS / Linux) from [GitHub Releases](https://github.com/AcaiHi/writing-manuals/releases), rename it to `wumanual` (`wumanual.exe` on Windows), and place it in a directory on your `PATH` (for example `~/.local/bin`, `/usr/local/bin`, or a Windows `bin` folder on `PATH`).
2. Place this repository in your Agent Skills directory:
   - **Claude Code**: `~/.claude/skills/writing-manuals/`
   - **Antigravity / Generic**: `<workspace>/.agents/skills/writing-manuals/` or your global skills directory
3. Verify `wumanual version` runs directly, then **start a new session** and ask your Agent to write your user manual.

### Option 2: Install from Source to `PATH` (Go 1.24+)

```bash
git clone https://github.com/AcaiHi/writing-manuals.git ~/.claude/skills/writing-manuals
cd ~/.claude/skills/writing-manuals/src
go install -ldflags "-s -w" .
```

> Ensure `$GOPATH/bin` (typically `~/go/bin`) is on your `PATH`, or use `go build -ldflags "-s -w" -o <dir-on-PATH>/wumanual .`.

> Platform note: `wumanual check` and `wumanual build --no-pdf` have **zero external dependencies**. Exact TOC page measurement and embedded-font PDF export require Windows + Microsoft Word (no Python or `pywin32` needed). `wumanual blank` uses PyMuPDF (`pip install pymupdf`) or Poppler (`pdftoppm`) for PDF rasterization. Legacy `scripts/*.py` remain available for compatibility.

---

## FAQ

**Q: Do I have to use `capturing-journeys` first?**
No. Pairing with its `manifest.json` saves time, but standalone screenshots, notes, or verbal walkthroughs work equally well.

**Q: Rebuilding fails because the previous PDF is open in Acrobat — how do I avoid that?**
On Windows, preview drafts with **SumatraPDF** (it never locks PDF files and hot-reloads on every rebuild), or pass `wumanual build --on-locked suffix` to write a suffixed copy without closing your viewer.

**Q: Can recipients edit the delivered Word file safely?**
Yes. Every paragraph uses the `Normal` style with no structural styles or auto-TOC fields, so copy edits will not break formatting; re-run `wumanual build` afterward if page numbers shift.

**Q: Can I run this on Linux or macOS without Microsoft Word?**
Yes. `wumanual check` and `wumanual build --no-pdf` run natively with zero dependencies, emitting a valid `.docx` (with `00` placeholder TOC numbers) ready for a final Windows Word pass when exporting PDF.
