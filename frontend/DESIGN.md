# Design language — Mini Kanban (SpecPulse)

## Direction & dials

- **Identity:** Editorial architectural developer workbench for humans and AI coding agents (`ENERGY 2 / RHYTHM 2 / MOTION 1`), grounded in curated **Color Hunt** Slate & Teal tones (`colorhunt.co` — `#222831` · `#393E46` · `#00ADB5` · `#EEEEEE`) and component patterns inspired by `21st.dev` and `ui.shadcn.com/examples`.
- **Palette (Color Hunt Editorial Slate & Teal — 20/20 pairs WCAG 2.2 AA verified >= 4.8:1):**
  - **Light Mode:** Cool Slate Mist canvas (`#F3F5F7`), pure crisp sheet surfaces (`#FFFFFF`), architectural slate column tracks (`#E8ECEF`), Ink Slate primary text (`#222831`), Charcoal muted ink (`#4A525D`), and WCAG AA Signal Teal accent (`#00737A`, hover `#005A60`, tinted surface `#E3F6F7`).
  - **Dark Mode:** Deep Slate canvas (`#161B21`), recessed lane track (`#1B2028`), Color Hunt Ink Slate cards (`#222831`), Charcoal hover/hairlines (`#2B323D` / `#393E46`), crisp Alabaster ink (`#EEEEEE`), and luminous Signal Teal accent (`#38D3DB`).
  - **Semantics:** Amber (`--color-warn`) for ADR/ERD drift and `REFACTOR` badges; Crimson (`--color-danger`) for `P0` urgent / `BLOCKED` / `REVOKED`; Emerald (`--color-success`) for verified completion and Live SSE.
- **Custom Component Contract (`src/components/ui/`):**
  - Zero unthemed OS/browser controls in UI: Custom token-themed `SelectField` (combobox + floating listbox), Custom `Checkbox` & `ChoiceList`, Custom interactive calendar `DatePickerField`, Custom `Dialog`, `Badge`, `SurfaceCard`, `SectionHeader`, `EmptyState`, `Skeleton`, and SVG-only `DataTable` sort indicators.
  - Zero hardcoded hex/rgb outside `tokens.css` (including dialog backdrop `--color-scrim`).
- **Responsive Density & Targets:**
  - Desktop (`pointer: fine`): `xs: 24px`, `sm: 28px`, `md: 34px` (exceeds WCAG 2.2 AA `24×24px`), compact Linear-style Kanban cards (`~114px`), full-viewport board with collapsible sidebar rail (`220px` / `60px`).
  - Mobile & touch (`pointer: coarse` or `< 48rem`): `44×44px` touch targets, `16px` input font, sticky header with slide-down `Menu` drawer, collapsible mobile filter bar, and single-column switcher.
