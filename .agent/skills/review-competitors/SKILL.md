---
name: review-competitors
description: >-
  Run a structured competitive feature review for a WoW addon or tool against
  leading CurseForge/Wago/community competitors, grounded in the actual codebase
  and producing a prioritized gap analysis (P0/P1/P2) and actionable roadmap.
  Use when the user asks to compare an addon or app against competitors, find
  missing features, or benchmark product parity.
---

# Competitive Feature Review Workflow

Conduct an evidence-based feature review comparing one or more local projects (WoW addons or companion tools) against leading competing projects in the same category.

## Core Principles
- **Verify against code, never guess:** Confirm every "present" or "missing" claim directly in the local codebase before writing the comparison.
- **No fabricated competitor claims:** Use web search (`search_web`) to verify what competitors actually ship, noting WoW flavor differences (Classic Era / Forever / TBC / Wrath / Retail / Midnight API restrictions).
- **Keep main context lean:** Delegate deep local codebase inventory to a `research` subagent while running web searches in parallel.
- **Privacy first:** Never include personal character names, account IDs, hostnames, or private local paths in reports or issues.

## Step-by-Step Procedure

### 1. Local Feature Inventory (Code-Verified)
For each target addon/project:
1. Read `README.md`, `<Addon>.toc`, and core Lua/source files (delegate broad code inspection to a `research` subagent if the repo has >5 files or >1,500 LOC).
2. Extract a concrete inventory of:
   - Core value proposition & supported WoW flavors / interface versions.
   - All user-facing features, slash commands, tracking metrics, data sources, integrations (LDB, Addon Compartment, LSM, Auctionator/TSM, etc.), alerts, filters, and export capabilities.
   - Known hard-coded limits or half-wired features (verify suspected gaps with targeted `rg` searches across the source).

### 2. Identify & Research Competitors
Select **5–8 relevant competitors** spanning:
- **Direct leaders** (highest-download CurseForge / Wago addons in the exact niche).
- **Classic / Forever specialists** (addons built specifically for Classic mechanics like 5/h lockouts, CLEU vs. `UNIT_COMBAT`, Aux/TSM).
- **Adjacent power-user tools** (broader suites or WeakAuras patterns users install alongside or instead of the addon).

For each competitor, run focused `search_web` queries covering:
- Core features, pricing/data integrations, alert & feedback mechanisms, filters/blacklists, automation/QoL, export/sharing, UI modes (compact/lite vs. full), and platform constraints (e.g., Retail 12.0+ CLEU restrictions).

### 3. Build the Comparative Matrix & Gap Analysis
Organize findings per target addon into four clear sections:
1. **Competitor Landscape Table:** Competitor name, core focus, and standout strengths.
2. **Our Competitive Advantages:** Concrete capabilities where our addon already beats or differentiates from the field (do not lose sight of strengths when planning features).
3. **Prioritized Feature Gaps (P0 / P1 / P2):**
   - **P0 (Table Stakes / Immediate High Impact):** High user expectation, solves daily friction, or unlocks obvious value already supported by existing data/hooks.
   - **P1 (Strong Differentiation):** Meaningful capability expansion that lets users replace an extra competitor addon.
   - **P2 (Optional / Niche):** Community/power-user extras; call out scope trade-offs explicitly so bloat is avoided.
   - Every gap row MUST include: `Priority`, `Feature`, `Reference Competitors`, `Verified Current State` (with code evidence), and `Concrete User Value`.
4. **Actionable Recommendations:** Separate **Quick Wins** (low effort, high impact) from **Strategic Game Changers** (larger architectural additions).

### 4. Output & Follow-Up
- Present extensive multi-addon reviews as a structured markdown artifact (e.g. `competitor_review.md`) and give the user a concise executive summary highlighting top Quick Wins, Game Changers, and any scope decisions.
- Follow workspace language rules: respond to the user in their preferred language (German in this workspace), while keeping any committed files, issues, or docs in English.
- If the user approves specific gaps, offer to file tracking issues (`gh issue create --repo kejith/wow-forever-dev` for private planning) or turn selected P0/P1 items into an implementation plan.
