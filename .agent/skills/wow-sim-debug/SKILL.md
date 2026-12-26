---
name: wow-sim-debug
description: Token-efficient combat engine and upgrade debugging workflow using wowdev CLI (db2, sim audit, sim explain, sim diff) before reading engine source files. Use for DPS/HPS/upgrade discrepancies, spec bugs, talent scaling, or item comparisons.
---

# Combat Engine Debugging Protocol

Never start by writing ad-hoc Python CSV scripts or reading 1,000-line engine files. Run targeted diagnostics first:

## 1. Audit Coverage & Baseline
```bash
just dev sim audit --char <Char> [--spec <Spec>] [--metric dps|hps|ttoom]
```
- Confirm detected `spec`, `metric`, `talentValues` (`tables` vs `basepoints`), baseline DPS/HPS/TTOOM, and active rotation.
- Check **Unmodeled spells/talents** immediately — always name unmodeled mechanics when reporting results to the user.

## 2. Explain Stat Weights & Item Comparisons
```bash
just dev sim explain --char <Char> [--item <ID>] [--vs <ID>] [--spec <Spec>]
```
- Inspect marginal stat weights (`sp`, `spShadow`, `hit`, `spellCrit`, `int`, `ap`, `agi`, `meleeCrit`, etc.) and exact item deltas in one call.

## 3. Verify Game Data Against DB2
```bash
just dev db2 spell "<Name or ID>"
just dev db2 talent "<Name or ID>"   # resolves TraitDefinitionEffectPoints + CurvePoint
just dev db2 item "<Name or ID>"
just dev db2 set "<Name or ID>"
```
- Remember: Forever multi-rank talent values live in `TraitDefinitionEffectPoints` + `CurvePoint`, **not** `SpellEffect.EffectBasePointsF`.

## 4. Targeted Code Inspection & Regression Diff
- Capture a baseline snapshot before editing:
  ```bash
  just dev sim snapshot --char <Char> --out /tmp/sim_before.json
  ```
- Locate exact functions via `just symbols sim/engine` or `gopls symbols <file>` and read only the needed line range.
- Iterate quickly with `just check-fast` (skips `TestGolden`, about 6 s).
- Compare after editing:
  ```bash
  just dev sim snapshot --char <Char> --out /tmp/sim_after.json
  just dev sim diff /tmp/sim_before.json /tmp/sim_after.json
  ```
- Finish with `just check` (short tests with `-race`, then all tests with `TestGolden`).
