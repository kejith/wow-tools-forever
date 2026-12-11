"""Canonical packaged WoW addon zip verifier.

Usage:
    python3 scripts/addon_kit/check_package.py <zip> [<zip> ...]

Validates that every release zip:
- Has no corrupt entries (`testzip() is None`).
- Contains exactly one top-level folder `<AddonName>/`.
- Includes `<AddonName>.toc` with `## Interface:` and `## Version:`.
- Ships every file listed in `.toc` (and any `<Script>`/`<Include>` target inside `.xml` files).
- Contains no unreferenced `.lua`/`.xml` files and no development/CI files.
"""
from __future__ import annotations

import glob
import os
import posixpath
import sys
import xml.etree.ElementTree as ET
import zipfile

NOT_SHIPPED = (
    "tests/", "docs/", ".github/", "README.md", "CONTRIBUTING.md",
    "GEMINI.md", ".release-changelog.md", "logo.png", "stylua.toml", ".pkgmeta", ".git",
)


def _xml_references(z: zipfile.ZipFile, prefix: str, rel_xml: str, seen: set[str]) -> set[str]:
    """Recursively collect `<Script file="..."/>` and `<Include file="..."/>` targets."""
    refs: set[str] = set()
    if rel_xml in seen:
        return refs
    seen.add(rel_xml)
    raw = z.read(f"{prefix}{rel_xml}").decode("utf-8-sig")
    root = ET.fromstring(raw)
    base_dir = posixpath.dirname(rel_xml)
    for elem in root.iter():
        tag = elem.tag.split("}")[-1]
        if tag in ("Script", "Include"):
            target = (elem.attrib.get("file") or "").strip().replace("\\", "/")
            if not target:
                continue
            resolved = posixpath.normpath(posixpath.join(base_dir, target))
            refs.add(resolved)
            if resolved.lower().endswith(".xml") and f"{prefix}{resolved}" in z.namelist():
                refs |= _xml_references(z, prefix, resolved, seen)
    return refs


def check_zip(path: str, expected_name: str | None = None) -> tuple[str, str, int]:
    """Verify a packaged addon zip. Returns `(addon_name, version, file_count)`."""
    with zipfile.ZipFile(path) as z:
        assert z.testzip() is None, f"corrupt entry in {path}"
        names = [n for n in z.namelist() if not n.endswith("/")]
        assert names, f"empty zip: {path}"
        roots = {n.split("/", 1)[0] for n in names if "/" in n}
        assert len(roots) == 1, f"expected single top-level folder, found: {sorted(roots)}"
        name = expected_name or next(iter(roots))
        prefix = f"{name}/"
        outside = [n for n in names if not n.startswith(prefix)]
        assert not outside, f"files outside {prefix}: {outside}"
        inner = [n[len(prefix):] for n in names]
        toc_name = f"{name}.toc"
        assert toc_name in inner, f"{toc_name} is missing"

        toc_text = z.read(f"{prefix}{toc_name}").decode("utf-8-sig")
        listed = [
            line.strip().replace("\\", "/")
            for line in toc_text.splitlines()
            if line.strip() and not line.strip().startswith("#")
        ]
        missing = [f for f in listed if f not in inner]
        assert not missing, f"listed in {toc_name} but not in the zip: {missing}"

        referenced: set[str] = set(listed)
        xml_seen: set[str] = set()
        for f in listed:
            if f.lower().endswith(".xml"):
                xml_refs = _xml_references(z, prefix, f, xml_seen)
                missing_xml = [r for r in sorted(xml_refs) if r not in inner]
                assert not missing_xml, f"referenced by {f} but not in the zip: {missing_xml}"
                referenced |= xml_refs

        unlisted_code = [f for f in inner if f.lower().endswith((".lua", ".xml")) and f not in referenced]
        assert not unlisted_code, f"unreferenced Lua/XML files in the zip: {unlisted_code}"

        extra = [n for n in inner if n.startswith(NOT_SHIPPED)]
        assert not extra, f"development files in the zip: {extra}"

        version = next(
            (line.split(":", 1)[1].strip() for line in toc_text.splitlines() if line.startswith("## Version:")),
            None,
        )
        assert version, f"## Version: missing in {toc_name}"
        iface = next(
            (line.split(":", 1)[1].strip() for line in toc_text.splitlines() if line.startswith("## Interface:")),
            None,
        )
        assert iface, f"## Interface: missing in {toc_name}"
        return name, version, len(inner)


if __name__ == "__main__":
    paths = [p for arg in sys.argv[1:] for p in (glob.glob(arg) or [arg])]
    if not paths:
        sys.exit("usage: check_package.py <zip> [<zip> ...]")
    for p in paths:
        addon_name, ver, count = check_zip(p)
        print(f"ok {os.path.basename(p)}: {addon_name} {ver}, {count} files")
