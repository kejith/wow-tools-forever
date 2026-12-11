# LibForever-1.0 (Staging)

Shared WoW Forever addon core and Dark Stone & Bronze UI library, staged in `wow-tools-forever` before publishing as a standalone GitHub repository (`kejith/LibForever-1.0`).

## Modules

- **`LibStub.lua`**: Minimal LibStub 1.0 registry.
- **`LibForeverCore-1.0.lua`**: Secret-value guards (`IsSecret`, `SafeNumber`), money/number formatters (`FormatMoney`, `FormatCompact`), Blizzard Settings registration (`RegisterSettings`), frame position persistence (`SaveFramePosition`, `RestoreFramePosition`), LDB registration (`RegisterLDB`), and a dependency-free draggable minimap button (`CreateMinimapButton`).
- **`LibForeverUI-1.0.lua`**: Canonical Dark Stone & Bronze `THEME`, pixel-snapped `Solid`, `FrameBox`, `Divider`, `FlatButton`, `SegmentedControl`, and `ApplyWindow` (header, close button, 6-dot resize grip with `OnHide` cleanup, `UISpecialFrames` registration).

## Planned `.pkgmeta` Integration

Once published to `https://github.com/kejith/LibForever-1.0`, companion addons (`GoldPerHour`, `WoWToolsForever`, `Scoopify`, `SetMarks`) can pull it cleanly via BigWigs Packager `externals:` without vendoring duplicates:

```yaml
externals:
  Libs/LibForever-1.0:
    url: https://github.com/kejith/LibForever-1.0
    tag: latest
```
