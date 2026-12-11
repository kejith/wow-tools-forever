# WoW Addon UX Standards & Core Library Reference

Reference standards distilled from the WoW Forever addon suite (`GoldPerHour`, `Scoopify`, `WoWToolsForever`, `SetMarks`). Load this file when designing new addon UIs, auditing UX regressions, or extracting shared components into `LibForever-1.0`.

## 1. Visual Design System (Dark Stone & Bronze)
- **Canonical Palette:** Warm dark stone canvas (`#0e0b08`), bars (`#16120d`), inset containers (`#0b0907`), elevated cards (`#19140f`), 1px bronze borders (`#5c4628`, hover `#9a7840`), gold accents (`#ffd100`), crimson primary actions (`#6e1915`).
- **Optional Theme Overrides:** Addons with expressive HUDs (e.g., Scoopify's `Velvet Rose` / `Vivid Rose`) may register theme presets on top of the same structural primitives rather than forking widget code.
- **Crisp Borders at All Scales:** Every 1px solid texture border MUST guard `SetSnapToPixelGrid(false)` and `SetTexelSnappingBias(0)` when available.
- **HUD Chrome Consistency:** Compact HUDs should stay visually aligned with their companion windows and expose at most 2–3 direct buttons or use an auto-hiding hover menu bar (`0.08s` hover-out grace, auto-flipping below when near the top of the screen) plus a `Lock HUD` toggle.

## 2. Interaction & Control Heuristics
- **Match Widget to Semantics:**
  - Independent boolean toggles -> **Checkbox**.
  - Mutually exclusive choices (2–4 options) -> **Segmented / Radio buttons** (never square checkboxes).
  - Mutually exclusive choices (5+ options or dynamic lists like LSM sounds) -> **Scrollable Dropdown** with outside-click dismissal (`GLOBAL_MOUSE_DOWN`) and search when >15 items.
  - Numeric ranges -> **Slider or Cyclers with left-click forward / right-click reverse** (plus custom input when exact thresholds matter).
- **Conditional Controls:** Never leave dead controls looking active. Disable (dim + explain why in tooltip) or collapse controls that have no effect in the current mode, theme, or tracking state.
- **Safe Hit Targets:** Inline row buttons (`checkbox`, `-`/`+`, `remove`) atop clickable rows MUST be at least `18×18`–`20×20` clickable area and consume mouse clicks cleanly without triggering the underlying row action.
- **Standard Shortcuts & Lifecycle:**
  - Main windows & popovers register in `UISpecialFrames` (Escape closes) and persist position/size safely clamped to screen bounds.
  - Drag/resize grips and hover crosshairs MUST implement `OnHide` to abort active drags/timers and clear custom cursors.
  - Hover tooltips MUST guard `GameTooltip:IsOwned(self)` before calling `GameTooltip:Hide()`.
  - Destructive actions (reset all, clear history, delete session) MUST confirm identically whether triggered from UI buttons or slash commands (or offer explicit `confirm` flag for macros).
  - Item rows and loot tiles MUST support `Shift+Click` to insert item links into chat and mention it in the tooltip.

## 3. Information Architecture & Discoverability
- **Every Addon Needs a Clickable Entry Point:** Provide Blizzard **Addon Compartment** + optional **Minimap button** + optional **LibDataBroker-1.1** via the shared launcher so closing a HUD never strands the user in slash-command-only land.
- **Meaningful Empty States:** Replace bare `"Nothing yet"` messages with a 1-line reason plus an actionable button or hint (e.g., `"Start a session or loot an item to begin tracking"`, `"Run /wtf sync to import desktop data"`).
- **No Silent Caps:** Never hardcode small fixed widget arrays (e.g., `for i = 1, 5`) that silently drop tabs, columns, or dropdown entries. Allocate dynamically or paginate/scroll.
- **Tooltips on Everything Non-Obvious:** Settings options, truncated tabs, icon-only buttons, and clickable headers MUST have localized tooltips.
- **Overlay Hygiene (Bags / Unit Frames):**
  - Place text labels over a subtle dark pill for contrast on bright icons.
  - Let users pick badge corner placement to avoid colliding with quest/upgrade/junk overlays.
  - Hook item tooltips to show full details that cannot fit on a 36×36 icon (e.g., full equipment set list).
  - Detect or warn gracefully when third-party bag/UI replacements bypass default frames.

## 4. Shared Core Library Boundaries (`kejith/LibForever-1.0`)
Package as an embedded `LibStub` library pulled via `.pkgmeta` `externals:` (zero separate user-facing addon dependencies, single-zip CurseForge/Wago install).

| Library | Scope & Responsibilities |
| --- | --- |
| **`LibForeverCore-1.0`** | Cross-flavor `Compat` (`IsSecret`, `RegisterEvents`, `SetResizeBounds`, `RegisterSettings`, `HookItemTooltip`, `HookInsertLink`, `PixelSnap`, `ApplyTooltipBackdrop`, `SetVerticalGradient`), `Locale` (flat/nested + live `SetLanguage`), `DB` (defaults/clamping/migration), `Slash` parser, `Format` (money, duration, UTF-8). |
| **`LibForeverUI-1.0`** | `Theme` (Dark Stone + preset registry), `Primitives` (`Solid`, `FrameBox`, `Divider`, `ItemIcon`, `RowArt`), `Widgets` (`FlatButton`, `CheckBox`, `SegmentedRadio`, `SearchBox`, `ScrollBar`, `ScrollableDropdown`, `KPICard`), `Window` (chrome, tabs, resize grip, placement), `HUD` (floating bar + auto-hide hover menu + lock + flash), `Settings` (declarative schema -> Blizzard Canvas OR embedded Dark tab), `Launcher` (AddonCompartment + Minimap + LDB). |
| **`LibForeverChart-1.0`** | Reusable widget pool + interactive multi-series / range-band / bar chart with safe `IsOwned` + `OnHide` crosshair cleanup. |
| **`LibForeverCapture-1.0`** | Automated PNG screenshot state machine, normalized frame box capture, and manifest export. |

## 5. Companion Dev-Kit (`scripts/addon_kit/`)
Keep offline tooling in parity with `LibForever-1.0`:
- `scaffold.py`: Generates `.pkgmeta` referencing `LibForever-1.0` instead of copying stale standalone theme files.
- `wow_harness.py`: Shared Lupa widget/API/timer harness with `.xml`/`Libs/` loader and locale parity checks supporting both `L["..."]` and `L.key` styles.
- `check_package.py`: Single canonical packager check validating `.toc` and `<Script>`/`<Include>` XML references and unlisted `.lua` files.
