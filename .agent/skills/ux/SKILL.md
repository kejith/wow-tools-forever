---
name: ux
description: >-
  Audit, simplify, and design World of Warcraft addon user interfaces and shared
  UI library components. Use when reviewing addon UX, diagnosing UI clutter or
  usability friction, consolidating controls/settings, checking empty states and
  discoverability, or deciding which widgets belong in a shared addon core library.
---

# WoW Addon UX Audit & Design Workflow

Use this skill to systematically review existing WoW addon interfaces (HUDs, dashboards, trackers, overlays, and settings panels) or design new ones that are compact, self-explanatory, visually consistent, and backed by reusable core components.

Detailed WoW addon UX heuristics, visual tokens, anti-patterns, and shared library boundaries live in [references/wow-addon-ux-standards.md](./references/wow-addon-ux-standards.md). Read it when designing new widgets, migrating to `LibForever-1.0`, or auditing specific UI patterns.

## Core Principles
- **In-game addon UX first:** Evaluate the WoW client experience directly from the Lua UI source (frames, layouts, anchors, tooltips, event flows, SavedVariables, locales) — never assume how a UI behaves without reading the widget code.
- **Clarity without losing power:** Simplify via progressive disclosure, conditional controls, hover-revealed chrome, and unified menus rather than deleting features.
- **Verify cross-flavor & localization impact:** Always check German (`deDE`) string lengths (~25–35% longer than English), non-integer UI scale pixel-snapping, `UISpecialFrames` Escape behavior, combat taint safety, and Midnight/Forever `issecretvalue` guards.
- **Extract once, fix everywhere:** Whenever a UI primitive, compat shim, or chrome pattern appears in two or more addons, design it as a reusable `LibForever-1.0` module rather than copy-pasting.

## Step-by-Step UX Audit Procedure

### 1. Inventory Every Surface & Entry Point
For each addon in scope (delegate multi-file reading to a `research` subagent for large repos):
1. Map all **entry points**: slash commands, Minimap button, Addon Compartment (`AddonCompartmentFunc`), `LibDataBroker`, Blizzard Settings (`Settings.RegisterCanvasLayoutCategory`), and in-world hooks (bags, tooltips, merchant, AH).
2. Map all **UI surfaces**: compact HUDs, popovers, main windows, tabs/sub-tabs, settings panels, popups, overlays, and tooltips.
3. Record exact dimensions, min/max resize bounds, row/column/tab caps, font styles, color palettes, and mouse/keyboard bindings.

### 2. Evaluate Against 5 Core UX Dimensions
Assess every surface systematically and cite exact `file:line` evidence:
1. **Comprehensibility & Mental Model:** Can a first-time user understand the current state (running vs. paused, live vs. historical, active mode) within 3 seconds? Are icons and button labels self-explanatory (no cryptic single letters like `H`/`R`)? Do visual controls match their semantics (e.g., radio/segmented controls for exclusive choices, checkboxes only for independent toggles)?
2. **Information Completeness & Feedback:**
   - **Empty / First-Run States:** Do empty views explain *why* they are empty and offer a clear next action?
   - **Discoverability:** Are click/right-click/Shift-click behaviors hinted visually or in tooltips? Do settings have hover explanations?
   - **State & Error Visibility:** Are background syncs, `/reload` requirements, active filters, or unsupported environments (e.g., third-party bag addons) communicated instead of failing silently?
3. **Compactness & Visual Hierarchy:**
   - Check title bars and narrow frames (`<= 280px`) for button crowding and `deDE` text clipping.
   - Check for redundant indicators (e.g., showing the same metric twice or stacking 3 badges for one state).
   - Check conditional visibility: disable or hide settings that have no effect in the current mode/theme.
4. **Consistency & Consolidation:**
   - Compare styling across windows inside the same addon and across sibling addons (theme palette, borders, scrollbars, resize grips, close buttons, confirmation popups).
   - Flag split/duplicated settings (e.g., options present in a HUD popover vs. dashboard settings with mismatched coverage).
   - Check functional/layout bugs: hardcoded loop caps dropping tabs/columns/dropdown items, `OnHide` drag/hover leaks, `GameTooltip:IsOwned` omissions, overlapping hit targets, and missing outside-click popover dismissal.
5. **Reusability & Core Library Fit:**
   - Build a cross-addon duplication matrix (primitives, chrome, charts, capture, compat, localization, launcher, settings, test harness).
   - Classify each candidate as **Core Lib (`LibForever-1.0`)**, **Dev-Kit (`scripts/addon_kit`)**, or **Addon-Specific**.

### 3. Deliver Actionable Output
Structure the review into five concise sections (use a markdown artifact for multi-addon reviews):
1. **Comprehensibility Scorecard & Critical UX Bugs** (bugs with `file:line` first).
2. **Missing Information & Onboarding Gaps**.
3. **Compactness & Clarity Improvements (Zero Feature Loss)** — concrete before/after design proposals per addon.
4. **Consolidation Opportunities** — merging split settings, entry points, and duplicate widgets.
5. **Shared Core Library Plan** — exact module boundaries, `LibStub`/`.pkgmeta` packaging strategy, adoption map, and incremental rollout phases.

## Verification Checklist When Implementing UX Changes
After applying UX edits to an addon:
- Run the addon's Lupa test suite (`uv run tests/test_addon.py`) and verify EN/DE locale parity.
- Run `wow:wow_lua_lint` and `wow:wow_toc_validate` where applicable.
- Check German label widths in fixed-width headers/tabs and verify `OnHide`, Escape (`UISpecialFrames`), outside-click popover dismiss, and `GameTooltip:IsOwned` cleanup.
- Run `python3 ../wow/scripts/privacy_check.py --repo <addon_dir> --all` before committing.
