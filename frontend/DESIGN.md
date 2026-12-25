# Design language — Mini Kanban (SpecPulse)

## Direction & dials

- **Identity:** Architectural drafting-sheet workbench for developers and AI coding agents (`ENERGY 2 / RHYTHM 2 / MOTION 1`).
- **Motif:** Monospace **Traceability & Lease Strip** (`FR-* · ADR-*` and `LEASE · agent`) anchored left on every task card and capsule view.
- **Palette:** Warm drafting paper ground (`--color-page`), crisp sheet panels (`--color-surface`), column tracks (`--color-track`), and one deliberate Deep Signal Pine accent (`--color-accent: #0f5c4c` light / `#5eead4` dark). Warning amber (`--color-warn`) marks ADR supersession impacts and `REFACTOR` backlog spawns; danger crimson (`--color-danger`) marks `BLOCKED` tasks and `REVOKED` MCP API keys.
- **Typography:** `--font-body` (`Inter` / system sans) for prose and labels; `--font-mono` with `font-variant-numeric: tabular-nums` for ticket codes, ADR IDs, file paths, and `mk_live_` API key prefixes.
- **Targets & Accessibility:** Every interactive control meets `--target` (`44px`), carries visible `:focus-visible` outlines, and preserves `4.5:1` text contrast and `3:1` control border contrast across light and dark themes.
