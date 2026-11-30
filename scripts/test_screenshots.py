# /// script
# requires-python = ">=3.11"
# dependencies = ["pillow>=10.0"]
# ///
"""Unit tests for scripts/screenshots.py (Lua manifest parsing, timestamp matching, and cropping)."""

from __future__ import annotations

import datetime as dt
import tempfile
from pathlib import Path

from PIL import Image

import screenshots as sc


def test_parse_saved_variables():
    text = r'''
    -- SavedVariables comment
    GoldPerHourDB = {
        ["version"] = "0.5.1",
        ["captureManifest"] = {
            ["addon"] = "GoldPerHour",
            ["screenW"] = 2560,
            ["screenH"] = 1440,
            ["started"] = "2026-11-30 06:20:01",
            ["startedEpoch"] = 1796016001,
            ["shots"] = {
                {
                    ["name"] = "hud",
                    ["before"] = "2026-11-30 06:20:01",
                    ["after"] = "2026-11-30 06:20:02",
                    ["ok"] = true,
                    ["box"] = { ["x0"] = 0.25, ["x1"] = 0.75, ["y0"] = 0.2, ["y1"] = 0.8 },
                },
                {
                    ["name"] = "overview",
                    ["before"] = "2026-11-30 06:20:04",
                    ["after"] = "2026-11-30 06:20:04",
                    ["ok"] = false,
                },
            },
        },
    }
    '''
    parsed = sc.parse_saved_variables(text)
    m = parsed["GoldPerHourDB"]["captureManifest"]
    assert m["addon"] == "GoldPerHour"
    assert m["screenW"] == 2560 and m["screenH"] == 1440
    assert len(m["shots"]) == 2
    assert m["shots"][0]["name"] == "hud" and m["shots"][0]["ok"] is True
    assert m["shots"][1]["ok"] is False
    print("ok test_parse_saved_variables")


def test_timestamp_parsing_and_matching():
    parsed = sc.parse_screenshot_timestamp("WoWScrnShot_113026_062002.png")
    assert parsed == (dt.datetime(2026, 11, 30, 6, 20, 2), 0), parsed
    assert sc.parse_screenshot_timestamp("unrelated.png") is None

    with tempfile.TemporaryDirectory() as tmp:
        d = Path(tmp)
        jpg = d / "WoWScrnShot_113026_062002.jpg"
        png1 = d / "WoWScrnShot_113026_062002.png"
        png2 = d / "WoWScrnShot_113026_062005.png"
        for p in (jpg, png1, png2):
            p.write_bytes(b"")

        shots = [
            {"name": "hud", "before": "2026-11-30 06:20:01", "after": "2026-11-30 06:20:02", "ok": True},
            {"name": "overview", "before": "2026-11-30 06:20:04", "after": "2026-11-30 06:20:04", "ok": True},
            {"name": "missing", "before": "2026-11-30 06:20:20", "after": "2026-11-30 06:20:21", "ok": True},
        ]
        pairs = sc.match_shots_to_files(shots, d)
        assert pairs[0][1] == png1, f"expected png preference, got {pairs[0][1]}"
        assert pairs[1][1] == png2, f"expected 1s rollover match, got {pairs[1][1]}"
        assert pairs[2][1] is None
    print("ok test_timestamp_parsing_and_matching")


def test_crop_math_and_end_to_end():
    # Bottom-left normalized box: x in [0.25, 0.75], yBottom in [0.2, 0.8] on 200x100 image
    # -> Pillow top-left: left=50, right=150, top=(1-0.8)*100=20, bottom=(1-0.2)*100=80
    box = {"x0": 0.25, "x1": 0.75, "y0": 0.2, "y1": 0.8}
    assert sc.compute_crop_box(box, 200, 100, padding=0) == (50, 20, 150, 80)
    assert sc.compute_crop_box(box, 200, 100, padding=10) == (40, 10, 160, 90)
    # Clamping near edges
    edge = {"x0": 0.0, "x1": 1.0, "y0": 0.0, "y1": 1.0}
    assert sc.compute_crop_box(edge, 200, 100, padding=24) == (0, 0, 200, 100)

    with tempfile.TemporaryDirectory() as tmp:
        wow_dir = Path(tmp) / "_forever_"
        sv_dir = wow_dir / "WTF" / "Account" / "ACC1" / "SavedVariables"
        scr_dir = wow_dir / "Screenshots"
        out_dir = Path(tmp) / "out"
        sv_dir.mkdir(parents=True)
        scr_dir.mkdir(parents=True)

        (sv_dir / "GoldPerHour.lua").write_text(
            '''
GoldPerHourDB = {
  ["version"] = "0.5.1",
  ["captureManifest"] = {
    ["addon"] = "GoldPerHour",
    ["version"] = "0.5.1",
    ["locale"] = "enUS",
    ["started"] = "2026-11-30 06:20:01",
    ["startedEpoch"] = 1796016001,
    ["shots"] = {
      {
        ["name"] = "hud",
        ["before"] = "2026-11-30 06:20:01",
        ["after"] = "2026-11-30 06:20:02",
        ["ok"] = true,
        ["box"] = { ["x0"] = 0.25, ["x1"] = 0.75, ["y0"] = 0.2, ["y1"] = 0.8 },
      },
    },
  },
}
''',
            encoding="utf-8",
        )
        Image.new("RGB", (200, 100), color=(30, 40, 50)).save(scr_dir / "WoWScrnShot_113026_062002.png")

        rc = sc.collect_addon("gph", wow_dir, None, out_dir, padding=10, no_crop=False, dry_run=False)
        assert rc == 0
        out_img = out_dir / "hud.png"
        assert out_img.is_file()
        with Image.open(out_img) as img:
            assert img.size == (120, 80), img.size
    print("ok test_crop_math_and_end_to_end")


if __name__ == "__main__":
    test_parse_saved_variables()
    test_timestamp_parsing_and_matching()
    test_crop_math_and_end_to_end()
