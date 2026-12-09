#!/usr/bin/env python3
# /// script
# requires-python = ">=3.11"
# dependencies = ["lupa"]
# ///
"""End-to-end test for scripts/addon_kit (wow_harness + scaffold)."""
from __future__ import annotations

import pathlib
import sys
import tempfile

KIT_DIR = pathlib.Path(__file__).resolve().parent
sys.path.insert(0, str(KIT_DIR))

from scaffold import scaffold
from wow_harness import WoWHarness, check_locale_parity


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

        missing, unused = check_locale_parity(out)
        assert not missing, missing
        assert not unused, unused


if __name__ == "__main__":
    test_scaffold_and_harness()
    print("addon_kit tests OK")
