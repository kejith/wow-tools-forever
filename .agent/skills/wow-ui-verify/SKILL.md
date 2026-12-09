---
name: wow-ui-verify
description: Token-efficient visual and layout verification workflow for the Wails desktop app and web dashboards. Prevents context bloat from loading dozens of full-page PNG screenshots directly into the main session.
---

# Token-Efficient UI Verification

Loading 20–40 full-resolution screenshots (`1280x2600`) into the main context wastes hundreds of thousands of tokens and triggers compactions. Follow this sequence instead:

## 1. Automated Text & Structure Checks First
- For desktop app JS/i18n/bindings:
  ```bash
  cd app && find renderer -name '*.js' -print0 | xargs -0 -n1 node --check && node --test renderer.test.js
  ```
- For translation updates, use `just dev i18n check|missing|add|prune` instead of reading the entire `app/renderer/locales/de.js`.

## 2. Inspect `report.json` Before Opening Any PNG
- After running a capture pass (`--capture` or `scripts/screenshots.py`), read `app/captures/report.json` first.
- Check for JS console errors, uncaught exceptions, empty sections, overflow metrics, or failed bridge calls directly in JSON.

## 3. Targeted Visual Review Only
- Only inspect the 1–3 PNGs corresponding to the pages you actually modified.
- If a full multi-page visual audit (>4 screenshots) is needed, delegate it to a subagent (`invoke_subagent`) with a clear checklist (overflow, overlapping labels, contrast, alignment, localization clipping) so raw image tokens stay out of the main conversation context.
