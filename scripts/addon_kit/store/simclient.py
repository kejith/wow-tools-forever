"""An addon in a client with real layout: the game API of its tests, the widgets of layout.lua."""
import os
import pathlib
import time

import paint

# Addons turn dates into times: the same everywhere, so the pictures are too.
os.environ["TZ"] = "UTC"
time.tzset()


class SimClient:
    """`lua` has the stubs of the tests loaded; `load` then runs the files of the addon and logs in."""

    def __init__(self, lua, load, setup=""):
        self.lua = lua
        host = lua.table_from({
            "measure": lambda t, f, s: sum(w for *_, w in paint.flow(t, f, s, 1e9)[0]),
            "wrap": lambda t, f, s, limit: max(sum(w for *_, w in line) for line in paint.flow(t, f, s, limit)),
            "lines": lambda t, f, s, limit: len(paint.flow(t, f, s, limit)),
            "atlas": self.atlas,
        })
        run = lua.eval("function(src, host) return assert(load(src, '@layout.lua'))(host) end")
        self.sim = run((pathlib.Path(__file__).parent / "layout.lua").read_text(encoding="utf-8"), host)
        lua.globals().Sim = self.sim
        lua.execute(setup)
        self.ns = load(lua)
        lua.globals().NS = self.ns

    def atlas(self, name):
        if name not in paint.ATLAS:
            return None
        _, (left, top, right, bottom), density = paint.ATLAS[name]
        return self.lua.table_from({"width": (right - left) / density, "height": (bottom - top) / density})

    def run(self, code):
        return self.lua.execute(code)

    def eval(self, code):
        return self.lua.eval(code)

    def size(self, name):
        """Width and height of a frame on the screen."""
        left, bottom, right, top = self.sim.rect(self.eval(name))
        return right - left, top - bottom

    def place(self, name, x, y, scale=1):
        """Puts a frame with its upper left corner at x, y in screen units."""
        self.run(f'local f = {name}; f:SetScale({scale}); f:ClearAllPoints(); f:SetPoint("TOPLEFT", UIParent, "TOPLEFT", {x / scale}, {-y / scale})')

    def render(self, base):
        """Paints the interface over a picture of 1366 x 768 units."""
        for item in self.sim.Draw().values():
            paint.paint(base, item)
        if missing := sorted(self.sim.missing.keys()):
            raise SystemExit(f"layout.lua does not know: {', '.join(missing)}")
        return base
