"""Shared Lupa-based WoW Forever (1.60.x / Interface 16001) addon test harness.

Reusable across WoWToolsForever, GoldPerHour, Scoopify, and future addons so
each repo does not need to duplicate 200+ lines of WoW frame/widget mocks.
"""
from __future__ import annotations

import pathlib
import re
from typing import Any

from lupa import LuaRuntime


class Widget:
    """Minimal WoW Frame / FontString / Texture / ScrollFrame mock."""

    def __init__(self, kind: str = "Frame", name: str | None = None, parent: Any = None):
        self.kind = kind
        self.name = name
        self.parent = parent
        self.shown = True
        self.width = 0.0
        self.height = 0.0
        self.text = ""
        self.texture = ""
        self.alpha = 1.0
        self.points: list[tuple[Any, ...]] = []
        self.scripts: dict[str, Any] = {}
        self.events: set[str] = set()
        self.children: list[Widget] = []
        self.backdrop: Any = None
        self.backdrop_color: tuple[Any, ...] | None = None
        self.backdrop_border: tuple[Any, ...] | None = None
        self.scroll_child: Any = None
        self.checked = False
        self.enabled = True
        self.min_val = 0.0
        self.max_val = 100.0
        self.value = 0.0

    # Visibility & sizing
    def Show(self): self.shown = True
    def Hide(self): self.shown = False
    def IsShown(self): return self.shown
    def IsVisible(self): return self.shown
    def SetShown(self, v): self.shown = bool(v)
    def SetSize(self, w, h): self.width, self.height = float(w), float(h)
    def SetWidth(self, w): self.width = float(w)
    def SetHeight(self, h): self.height = float(h)
    def GetWidth(self): return self.width
    def GetHeight(self): return self.height
    def GetSize(self): return self.width, self.height
    def SetAlpha(self, a): self.alpha = float(a)
    def GetAlpha(self): return self.alpha
    def SetScale(self, _s): pass
    def GetScale(self): return 1.0
    def GetName(self): return self.name
    def GetParent(self): return self.parent

    # Positioning
    def SetPoint(self, *args): self.points.append(args)
    def ClearAllPoints(self): self.points.clear()
    def SetAllPoints(self, target=None): self.points = [("ALL", target or self.parent)]
    def GetPoint(self, idx=1): return self.points[idx - 1] if 0 < idx <= len(self.points) else None
    def SetMovable(self, _v): pass
    def SetResizable(self, _v): pass
    def SetResizeBounds(self, *args): pass
    def SetMinResize(self, *args): pass
    def SetMaxResize(self, *args): pass
    def SetClampedToScreen(self, _v): pass
    def EnableMouse(self, _v): pass
    def EnableMouseWheel(self, _v): pass
    def RegisterForDrag(self, *args): pass
    def StartMoving(self): pass
    def StartSizing(self, *args): pass
    def StopMovingOrSizing(self): pass
    def SetFrameStrata(self, _s): pass
    def SetFrameLevel(self, _l): pass
    def GetFrameLevel(self): return 1
    def Raise(self): pass

    # Backdrop & visuals
    def SetBackdrop(self, bd): self.backdrop = bd
    def SetBackdropColor(self, *rgba): self.backdrop_color = rgba
    def SetBackdropBorderColor(self, *rgba): self.backdrop_border = rgba
    def SetColorTexture(self, *rgba): self.texture = f"color:{rgba}"
    def SetTexture(self, tex): self.texture = str(tex) if tex is not None else ""
    def GetTexture(self): return self.texture
    def SetTexCoord(self, *args): pass
    def SetVertexColor(self, *args): pass
    def SetBlendMode(self, _m): pass
    def SetSnapToPixelGrid(self, _v): pass
    def SetTexelSnappingBias(self, _v): pass
    def SetHitRectInsets(self, *args): pass

    # Text & fonts
    def SetText(self, txt): self.text = "" if txt is None else str(txt)
    def GetText(self): return self.text
    def SetFormattedText(self, fmt, *args): self.text = fmt % args if args else fmt
    def SetTextColor(self, *args): pass
    def SetJustifyH(self, _j): pass
    def SetJustifyV(self, _j): pass
    def SetWordWrap(self, _v): pass
    def SetFont(self, *args): pass
    def SetFontObject(self, _f): pass
    def GetStringWidth(self): return float(len(self.text) * 7)
    def GetStringHeight(self): return 14.0
    def SetNormalFontObject(self, _f): pass
    def SetHighlightFontObject(self, _f): pass
    def SetNormalTexture(self, tex): self.texture = str(tex)
    def SetPushedTexture(self, _tex): pass
    def SetHighlightTexture(self, _tex): pass

    # Buttons, CheckButtons, EditBoxes, ScrollFrames, StatusBars
    def RegisterForClicks(self, *args): pass
    def SetChecked(self, v): self.checked = bool(v)
    def GetChecked(self): return self.checked
    def Enable(self): self.enabled = True
    def Disable(self): self.enabled = False
    def SetEnabled(self, v): self.enabled = bool(v)
    def IsEnabled(self): return self.enabled
    def SetScrollChild(self, child): self.scroll_child = child
    def GetScrollChild(self): return self.scroll_child
    def SetVerticalScroll(self, _v): pass
    def GetVerticalScroll(self): return 0.0
    def GetVerticalScrollRange(self): return 0.0
    def SetMinMaxValues(self, lo, hi): self.min_val, self.max_val = float(lo), float(hi)
    def SetValue(self, v): self.value = float(v)
    def GetValue(self): return self.value
    def SetStatusBarTexture(self, tex): self.texture = str(tex)
    def SetStatusBarColor(self, *args): pass

    # Child factory methods
    def CreateFontString(self, name=None, _layer=None, _inherits=None, _sublevel=None):
        fs = Widget("FontString", name, self)
        self.children.append(fs)
        return fs

    def CreateTexture(self, name=None, _layer=None, _inherits=None, _sublevel=None):
        tx = Widget("Texture", name, self)
        self.children.append(tx)
        return tx

    # Events & scripts
    def RegisterEvent(self, ev): self.events.add(str(ev))
    def UnregisterEvent(self, ev): self.events.discard(str(ev))
    def UnregisterAllEvents(self): self.events.clear()
    def SetScript(self, name, fn): self.scripts[str(name)] = fn
    def GetScript(self, name): return self.scripts.get(str(name))
    def HookScript(self, name, fn):
        prev = self.scripts.get(str(name))
        if prev is None:
            self.scripts[str(name)] = fn
        else:
            def combined(*args):
                prev(*args)
                fn(*args)
            self.scripts[str(name)] = combined

    def Click(self, button="LeftButton"):
        fn = self.scripts.get("OnClick")
        if fn:
            fn(self, button)


class WoWHarness:
    """Minimal simulated WoW Forever Lua runtime for unit testing addons."""

    def __init__(self, locale: str = "enUS"):
        self.lua = LuaRuntime(unpack_returned_tuples=True)
        self.locale = locale
        self.now = 1000.0
        self.epoch = 1700000000.0
        self.frames: list[Widget] = []
        self.prints: list[str] = []
        self.timers: list[tuple[float, Any]] = []
        self._install_globals()

    def _install_globals(self):
        g = self.lua.globals()
        # WoW runs Lua 5.1 where unpack/tinsert/tremove/format/str* are globals.
        g.unpack = g.table.unpack
        g.tinsert = g.table.insert
        g.tremove = g.table.remove
        g.format = g.string.format
        g.UIParent = Widget("Frame", "UIParent")
        g.UISpecialFrames = self.lua.table()
        g.SlashCmdList = self.lua.table()
        g.DEFAULT_CHAT_FRAME = Widget("ScrollingMessageFrame", "DEFAULT_CHAT_FRAME")
        g.DEFAULT_CHAT_FRAME.AddMessage = lambda _s, msg, *_a: self.prints.append(str(msg))
        g.print = lambda *args: self.prints.append(" ".join(str(a) for a in args))
        g.GetLocale = lambda: self.locale
        g.UnitName = lambda _u="player": "TestHero"
        g.GetRealmName = lambda: "TestRealm"
        g.UnitClass = lambda _u="player": ("Warlock", "WARLOCK", 9)
        g.UnitLevel = lambda _u="player": 60
        g.GetTime = lambda: self.now
        g.time = lambda: int(self.epoch)
        g.strmatch = lambda s, p: self.lua.eval("string.match")(s, p)
        g.strtrim = lambda s: str(s).strip()
        g.strsplit = lambda sep, s: tuple(str(s).split(str(sep)))
        g.wipe = self.lua.eval("function(t) for k in pairs(t) do t[k] = nil end return t end")
        g.CopyTable = self.lua.eval(
            "function(t) local c = {} for k,v in pairs(t) do c[k] = type(v)=='table' and CopyTable(v) or v end return c end"
        )
        g.CreateFrame = self._create_frame
        g.C_Timer = self.lua.table_from({
            "After": lambda delay, fn: self.timers.append((self.now + float(delay), fn)),
        })
        g.PlaySoundFile = lambda *_a: True
        g.PlaySound = lambda *_a: True

    def advance(self, seconds: float) -> int:
        """Advance virtual time and fire any C_Timer.After callbacks due up to the new time."""
        target = self.now + float(seconds)
        fired = 0
        while True:
            due = [i for i, (at, _fn) in enumerate(self.timers) if at <= target]
            if not due:
                break
            due.sort(key=lambda idx: self.timers[idx][0])
            at, fn = self.timers.pop(due[0])
            dt = max(0.0, at - self.now)
            self.now = at
            self.epoch += dt
            fn()
            fired += 1
        rem = max(0.0, target - self.now)
        self.now = target
        self.epoch += rem
        return fired

    def _create_frame(self, kind="Frame", name=None, parent=None, _template=None):
        w = Widget(str(kind), str(name) if name else None, parent)
        self.frames.append(w)
        if name:
            self.lua.globals()[str(name)] = w
        return w

    def fire_event(self, event: str, *args):
        for f in list(self.frames):
            if event in f.events and "OnEvent" in f.scripts:
                f.scripts["OnEvent"](f, event, *args)

    def run_slash(self, key: str, msg: str = ""):
        fn = self.lua.globals().SlashCmdList[key]
        if fn is None:
            raise KeyError(f"SlashCmdList[{key!r}] not registered")
        fn(msg)

    def load_toc(self, addon_dir: pathlib.Path, addon_name: str):
        toc_path = addon_dir / f"{addon_name}.toc"
        if not toc_path.is_file():
            raise FileNotFoundError(toc_path)
        ns = self.lua.table()
        for raw in toc_path.read_text(encoding="utf-8").splitlines():
            line = raw.strip()
            if not line or line.startswith("#"):
                continue
            lua_file = addon_dir / line.replace("\\", "/")
            if lua_file.suffix.lower() != ".lua":
                continue
            code = lua_file.read_text(encoding="utf-8")
            chunk = self.lua.eval(f"function(...) {code}\nend")
            chunk(addon_name, ns)
        return ns


def check_locale_parity(addon_dir: pathlib.Path, locales_file: str = "Locales.lua") -> tuple[set[str], set[str]]:
    """Verify every L["..."] key used in Lua files exists in deDE and vice versa."""
    used: set[str] = set()
    use_rx = re.compile(r'\bL\[\s*"((?:\\.|[^"\\])*)"\s*\]')
    for p in sorted(addon_dir.glob("*.lua")):
        if p.name == locales_file:
            continue
        text = p.read_text(encoding="utf-8")
        for m in use_rx.finditer(text):
            used.add(m.group(1))
    loc_text = (addon_dir / locales_file).read_text(encoding="utf-8")
    defined = set(re.findall(r'\[\s*"((?:\\.|[^"\\])*)"\s*\]\s*=', loc_text))
    missing = used - defined
    unused = defined - used
    return missing, unused


def assert_locale_table_parity(en_table: Any, de_table: Any, allow_untranslated: set[str] | None = None) -> tuple[set[str], set[str]]:
    """Compare two Lua locale tables (e.g. EN vs DE) and return (missing_in_de, extra_in_de)."""
    skip = allow_untranslated or set()
    en_keys = {str(k) for k in en_table}
    de_keys = {str(k) for k in de_table}
    missing = (en_keys - de_keys) - skip
    extra = de_keys - en_keys
    return missing, extra
