#!/usr/bin/env python3
# /// script
# requires-python = ">=3.11"
# dependencies = ["lupa"]
# ///
"""End-to-end test for scripts/addon_kit (wow_harness, scaffold, check_package, libforever)."""
from __future__ import annotations

import pathlib
import sys
import tempfile
import zipfile

KIT_DIR = pathlib.Path(__file__).resolve().parent
sys.path.insert(0, str(KIT_DIR))

from check_package import check_zip
from scaffold import scaffold
from wow_harness import WoWHarness, assert_locale_table_parity, check_locale_parity


def test_scaffold_and_harness():
    with tempfile.TemporaryDirectory() as tmp:
        out = pathlib.Path(tmp) / "SampleAddon"
        scaffold("SampleAddon", "Sample Addon", "/sample", out, cf_id="999999")

        assert (out / "SampleAddon.toc").is_file()
        assert (out / "Theme.lua").is_file()
        assert (out / ".pkgmeta").is_file()
        assert (out / ".github" / "workflows" / "release.yml").is_file()

        h = WoWHarness(locale="deDE")
        ns = h.load_toc(out, "SampleAddon")
        h.fire_event("ADDON_LOADED", "SampleAddon")
        assert ns.frame.IsShown() is False
        h.run_slash("SAMPLEADDON")
        assert ns.frame.IsShown() is True
        h.run_slash("SAMPLEADDON")
        assert ns.frame.IsShown() is False

        # Test virtual clock & C_Timer.After via advance()
        fired = []
        h.lua.globals()._record = lambda tag: fired.append((tag, h.now))
        h.lua.execute('C_Timer.After(5, function() _record("b") end); C_Timer.After(2, function() _record("a") end)')
        assert h.advance(3) == 1
        assert fired == [("a", 1002.0)], fired
        assert h.advance(5) == 1
        assert fired == [("a", 1002.0), ("b", 1005.0)], fired

        missing, unused = check_locale_parity(out)
        assert not missing, missing
        assert not unused, unused

        # Key-table locale parity helper
        en = h.lua.table_from({"a": "One", "b": "Two", "brand": "WoW"})
        de = h.lua.table_from({"a": "Eins", "b": "Zwei"})
        m2, e2 = assert_locale_table_parity(en, de, allow_untranslated={"brand"})
        assert not m2 and not e2, (m2, e2)


def test_check_package_zip():
    with tempfile.TemporaryDirectory() as tmp:
        root = pathlib.Path(tmp)

        # Valid zip with XML <Script> reference
        good = root / "GoodAddon-1.0.0.zip"
        with zipfile.ZipFile(good, "w") as z:
            z.writestr("GoodAddon/GoodAddon.toc", "## Interface: 16001\n## Version: 1.0.0\nembeds.xml\nMain.lua\n")
            z.writestr("GoodAddon/embeds.xml", '<Ui><Script file="Libs/Helper.lua"/></Ui>\n')
            z.writestr("GoodAddon/Libs/Helper.lua", "return true\n")
            z.writestr("GoodAddon/Main.lua", "local x = 1\n")
        name, ver, count = check_zip(str(good))
        assert (name, ver, count) == ("GoodAddon", "1.0.0", 4), (name, ver, count)

        # Unlisted Lua file must fail
        bad_unlisted = root / "BadUnlisted.zip"
        with zipfile.ZipFile(bad_unlisted, "w") as z:
            z.writestr("BadAddon/BadAddon.toc", "## Interface: 16001\n## Version: 1.0.0\nMain.lua\n")
            z.writestr("BadAddon/Main.lua", "local x = 1\n")
            z.writestr("BadAddon/Orphan.lua", "local y = 2\n")
        try:
            check_zip(str(bad_unlisted))
            raise AssertionError("expected unlisted lua failure")
        except AssertionError as exc:
            assert "unreferenced Lua/XML" in str(exc), exc

        # Dev file in zip must fail
        bad_dev = root / "BadDev.zip"
        with zipfile.ZipFile(bad_dev, "w") as z:
            z.writestr("BadAddon/BadAddon.toc", "## Interface: 16001\n## Version: 1.0.0\nMain.lua\n")
            z.writestr("BadAddon/Main.lua", "local x = 1\n")
            z.writestr("BadAddon/README.md", "# dev\n")
        try:
            check_zip(str(bad_dev))
            raise AssertionError("expected dev file failure")
        except AssertionError as exc:
            assert "development files" in str(exc), exc


def test_libforever_staging():
    h = WoWHarness(locale="enUS")
    lib_dir = KIT_DIR / "libforever"
    for fname in ("LibStub.lua", "LibForeverCore-1.0.lua", "LibForeverUI-1.0.lua"):
        h.lua.execute((lib_dir / fname).read_text(encoding="utf-8"))

    core, core_minor = h.lua.eval('LibStub("LibForeverCore-1.0")')
    ui, ui_minor = h.lua.eval('LibStub("LibForeverUI-1.0")')
    assert core_minor == 1 and ui_minor == 1
    assert core.FormatMoney(123456, False) == "12g 34s 56c"
    assert core.FormatMoney(-505, False) == "-5s 5c"
    assert core.FormatCompact(15400) == "15.4k"
    assert core.FormatCompact(2500000) == "2.5M"
    assert core.SafeNumber("42.5") == 42.5
    assert core.SafeNumber("abc") is None

    # Minimap button creation + placement
    mm = core.CreateMinimapButton(h.lua.table_from({"name": "TestLibMM", "icon": "Interface\\Icons\\INV_Misc_Coin_01"}))
    assert mm.GetName() == "TestLibMM"

    # UI ApplyWindow & SegmentedControl
    win = h.lua.eval('CreateFrame("Frame", "TestLibWin", UIParent)')
    ui.ApplyWindow(win, "LibForever Window", 300, 200)
    assert win.title.GetText() == "LibForever Window"
    assert "TestLibWin" in [v for v in h.lua.globals().UISpecialFrames.values()]

    selected = ["a"]
    opts = h.lua.eval('{ { value = "a", label = "Alpha" }, { value = "b", label = "Beta" } }')
    seg = ui.SegmentedControl(win, opts, lambda: selected[0], lambda v: selected.__setitem__(0, v))
    assert seg.buttons[1].active is True and seg.buttons[2].active is False
    seg.buttons[2].Click()
    assert selected[0] == "b" and seg.buttons[2].active is True and seg.buttons[1].active is False


if __name__ == "__main__":
    test_scaffold_and_harness()
    test_check_package_zip()
    test_libforever_staging()
    print("addon_kit tests OK")
