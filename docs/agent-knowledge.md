# Agent Domain Knowledge & Development Playbook

Shared technical reference for all AI coding agents (Claude Code, Antigravity, etc.) working on the WoW Tools Forever ecosystem. Keep this file **public-safe** (no account IDs, usernames, personal character names, or private infrastructure details).

---

## 1. WoW Forever Game-Data Rules

### Talent Per-Rank Values Live in Trait Tables (Not `SpellEffect`)
WoW Forever uses a single `SpellID` for multi-rank talents. `SpellEffect.EffectBasePointsF` on a talent spell stores only a single rank's value (sometimes rank 1, sometimes max rank) and **must not** be used as the per-rank value.

Exact per-rank values come from three DB2 CSV tables (wago.tools product `wowf`, cached in `scripts/cache/`):
1. `TraitDefinition` (`SpellID` -> `ID`)
2. `TraitDefinitionEffectPoints` (`TraitDefinitionID`, `EffectIndex`, `CurveID`)
3. `CurvePoint` (`CurveID`, `Pos_0` = rank, `Pos_1` = value)
4. `TraitNodeEntry.MaxRanks` gives the rank count.

`sim/talents` reads these tables automatically (`catalog.TalentValue`) and falls back to `SpellEffect` only if missing from cache (`talentValues: "basepoints"` in coverage output).
Use `wowdev db2 talent <query>` instead of writing ad-hoc Python CSV scripts.

### Downranking Formula (`engine.RankBonusShare`)
Direct and periodic **heals** use the rank's `SpellLevels.MaxLevel`:

$$\text{share} = \operatorname{clamp}\!\left(1 - (L - \text{MaxLevel} - 12) \times 0.05,\; 0,\; 1\right)$$

- Most ranks stop growing 5 levels after learning (`MaxLevel = T + 5`), matching community rule `1 - (L - 17 - T) * 0.05`; early ranks like Lesser Heal Rank 1 (levels 1–3) only match the `MaxLevel` form.
- Applies to direct and periodic heals only; damage spells and Power Word: Shield receive full spell-power scaling.

### Combat Engine Audit Discipline
Before reporting DPS/HPS/upgrade conclusions from `sim/`, always run `wowdev sim audit --char <Char>` (or compare modeled spells/talents against the character's exported spellbook and talents) and explicitly name any unmodeled spells, talents, procs, or set bonuses.

### External Forever Theorycraft & Cross-Check References
All fan sites may contain beta-era assumptions (e.g. differing on DoT crits, snapshotting, GCD haste) — cross-check against DB2 and combat logs:
- **Downranking:** `https://foreverchanges.pro/downranking` and `https://foreverchanges.pro/downrank-calculator`
- **Warlock ruleset (level 60 cross-check):** `https://github.com/XNWLK/WarlockSIM` (`MECHANICS.md`)
- **Simulators:** `https://foreverdb.net/sim`, `https://woweternity.com/forever/sim`
- **Healing calculator:** `https://foreverhealing-tc.netlify.app/`
- **Situational rotation guides:** `https://wowforever.be/classes/warlock/affliction/`, `https://www.warcrafttavern.com/forever/guides/affliction-warlock/`, `https://conquestcapped.com/guides/wow-forever/wow-forever-holy-priest-rotation/`, `https://wowforevertierlist.com/classes/priest/healer`

---

## 2. Token-Saving Agent Workflow Rules

1. **Prefer `wowdev` over ad-hoc Python one-liners:**
   - DB2 lookups: `wowdev db2 spell|talent|item|set <query>`
   - SavedVariables inspection: `wowdev sv <file> [--key ...] [--summary]`
   - Engine debugging: `wowdev sim explain --char <C> --item <A> [--vs <B>]`, `wowdev sim audit --char <C> [--pet imp|succubus|felhunter|sacrifice[-shadow|-fire]|none]` (without `--pet` a sacrifice buff in the snapshot decides; the audit prints the pet as an assumption line), `wowdev sim diff <base.json> <head.json>`
   - Translations: `wowdev i18n check|missing|add|prune` — **never read full 1,000+ line locale files** (`de.js`, `locale_de.json`, `Locales.lua`) just to add a few keys.
2. **Prefer `just` targets over chained shell commands:**
   - Fast loop while iterating: `just check-fast` (skips `TestGolden`, about 6 s, and `-race`; finishes in a few seconds).
   - Full verification before finishing: `just check` (or `just check-all` across companion repos).
   - Privacy check before committing: `just privacy-check` (also enforced by the git pre-commit hook).
3. **Prefer symbol lookup over full-file reads / broad greps:**
   - Go symbols: `gopls symbols <file>` or `python3 scripts/symbols.py <path>`
   - Lua/JS symbols: `python3 scripts/symbols.py <path>`
   - Read only the relevant line range after locating the symbol.
4. **Keep main context lean:**
   - Delegate broad multi-file exploration and multi-screenshot UI reviews to subagents.
   - Prefer `app/captures/report.json` (structured layout/error metrics) before opening raw PNG screenshots; only inspect specific screenshots when diagnosing a visual issue.
   - Start a fresh session after finishing a feature or release instead of carrying 200k+ token sessions across unrelated tasks.
5. **CI monitoring:** Never poll `gh run list` in a loop or run `sleep`. Check once or let background/non-blocking notification handle CI completion.
