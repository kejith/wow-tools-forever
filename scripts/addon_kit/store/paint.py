"""Paints the drawing list of layout.lua: text with the game's font, textures from a local export of its art.

The art belongs to Blizzard and is not part of any repository: build/gameart of the addon (git-ignored) holds
FRIZQT__.TTF, the icons as icons/<name or FileDataID>.png and everything else in the folders of the game
(interface/buttons/...). What is missing there is noted in MISSING. The textures of the addon come from its repository.
"""
import functools
import math
import os
import pathlib
import re

import numpy as np
from PIL import Image, ImageChops, ImageDraw, ImageFont

ROOT = pathlib.Path(os.environ["ADDON_ROOT"])  # set by scripts/kit.py of the addon
BUILD = ROOT / "build"
if not (BUILD / "gameart").is_dir():  # a worktree has no export of its own
    BUILD = pathlib.Path(os.environ.get("ADDON_MAIN_CHECKOUT", ROOT)) / "build"
ART = BUILD / "gameart"
SCALE = 2
MISSING = set()

# Atlas pieces the addons use. name: (sheet, (left, top, right, bottom), pixels per unit)
TIP, TIP_V = "tooltips/uiframetooltipc60", "tooltips/uiframetooltipverticalc60"
SEARCH = "shop/catalogshopc60"
ATLAS = {
    "Tooltip-NineSlice-CornerTopLeft": (TIP, (1, 37, 8, 44), 1),
    "Tooltip-NineSlice-CornerTopRight": (TIP, (1, 46, 8, 53), 1),
    "Tooltip-NineSlice-CornerBottomLeft": (TIP, (1, 19, 8, 26), 1),
    "Tooltip-NineSlice-CornerBottomRight": (TIP, (1, 28, 8, 35), 1),
    "_Tooltip-NineSlice-EdgeTop": (TIP, (0, 10, 16, 17), 1),
    "_Tooltip-NineSlice-EdgeBottom": (TIP, (0, 1, 16, 8), 1),
    "!Tooltip-NineSlice-EdgeLeft": (TIP_V, (1, 0, 8, 16), 1),
    "!Tooltip-NineSlice-EdgeRight": (TIP_V, (10, 0, 17, 16), 1),
    "RedButton-Exit": ("buttons/redbuttons2xc60", (67, 1, 131, 65), 2),
    "common-search-border-left": (SEARCH, (227, 1, 243, 41), 2),
    "common-search-border-middle": (SEARCH, (1, 1, 225, 41), 2),
    "common-search-border-right": (SEARCH, (1, 43, 17, 83), 2),
    "common-search-magnifyingglass": ("common/commonsearch", (19, 85, 43, 109), 2),
    "questlog-icon-setting": ("questframe/questlogframe2x", (825, 123, 855, 155), 2),
}

ESCAPE = re.compile(
    r"\|T(?P<tex>[^|]*)\|t|\|A[^|]*\|a|\|cn[^:|]*:|\|c(?P<color>[0-9a-fA-F]{8})|(?P<reset>\|r)|\|H.*?\|h|\|h|\|K(?P<k>.*?)\|k|(?P<pipe>\|\|)", re.S
)


@functools.lru_cache(None)
def font(name, size, scale=1):
    return ImageFont.truetype(str(ART / "FRIZQT__.TTF"), round(size * scale))


@functools.lru_cache(200000)
def width(text: str, name: str, size: float) -> float:
    return font(name, size, 8).getlength(text) / 8


def pieces(text: str):
    """Yields (kind, value, color): kind is "text" or "tex"."""
    pos, color = 0, None
    for m in ESCAPE.finditer(text):
        if m.start() > pos:
            yield "text", text[pos : m.start()], color
        pos = m.end()
        if m.group("tex") is not None:
            parts = m.group("tex").split(":")
            h = float(parts[1])
            yield "tex", (parts[0], float(parts[2]) if len(parts) > 2 else h, h), color
        elif m.group("color"):
            c = m.group("color")
            color = tuple(int(c[i : i + 2], 16) for i in (2, 4, 6))
        elif m.group("reset"):
            color = None
        elif m.group("k") is not None:
            yield "text", "BNet", color
        elif m.group("pipe"):
            yield "text", "|", color
    if pos < len(text):
        yield "text", text[pos:], color


@functools.lru_cache(20000)
def flow(text: str, name: str, size: float, limit: float):
    """Breaks text into lines of (kind, value, color, width)."""
    words = []
    for kind, value, color in pieces(text):
        if kind == "tex":
            tex, tw, th = value
            tw, th = tw or size, th or size  # 0 in an inline texture means the height of the font
            words.append((kind, (tex, tw, th), color, tw))
            continue
        for part in re.findall(r"\n|[^\S\n]+|\S+", value):
            words.append(("text", part, color, 0 if part == "\n" else width(part, name, size)))
    lines, line, used = [], [], 0.0
    for word in words:
        kind, value, color, w = word
        if value == "\n":
            lines.append(line)
            line, used = [], 0.0
            continue
        space = kind == "text" and value.isspace()
        if used + w > limit + 0.01 and line and not space:
            while line and line[-1][0] == "text" and line[-1][1].isspace():
                line.pop()
            lines.append(line)
            line, used = [], 0.0
        if w > limit and kind == "text":
            chunk = ""
            for ch in value:
                if width(chunk + ch, name, size) > limit and chunk:
                    lines.append([("text", chunk, color, width(chunk, name, size))])
                    chunk = ""
                chunk += ch
            value, w = chunk, width(chunk, name, size)
        line.append((kind, value, color, w))
        used += w
    lines.append(line)
    return lines


def text(base, i, clip):
    size, k = i.size * i.scale, SCALE
    left = i.l + (i.inset or 0) * i.scale
    limit = (i.r - left) / i.scale
    lines = flow(i.text, i.font, i.size, limit + 0.6 if i.wrap else 1e9)
    f = font(i.font, size, k)
    step = (round(i.size * 1.21) + i.spacing) * i.scale
    height = step * len(lines) - i.spacing * i.scale
    top = i.t if i.top else (i.t + i.b) / 2 + height / 2
    color = rgba(i.r1, i.g1, i.b1, i.a)
    layer = Image.new("RGBA", (clip[2] - clip[0], clip[3] - clip[1]), (0, 0, 0, 0))
    d = ImageDraw.Draw(layer)
    H = base.size[1]
    for n, line in enumerate(lines):
        total = sum(w for *_, w in line)
        if not i.wrap and total > limit + 1:
            line = ellipsis(line, limit, i.font, i.size)
            total = sum(w for *_, w in line)
        x = left if i.justify == "LEFT" else i.r - total * i.scale if i.justify == "RIGHT" else (i.l + i.r - total * i.scale) / 2
        y = H - (top - n * step) * k
        for kind, value, own, w in line:
            px = round(x * k) - clip[0]
            if kind == "tex":
                file, tw, th = value
                if image(file) is not None:
                    tex = image(file).resize((round(tw * k * i.scale), round(th * k * i.scale)), Image.LANCZOS)
                    spare = Image.new("RGBA", layer.size, (0, 0, 0, 0))
                    spare.paste(tex, (px, round(y - clip[1] + (step * k - tex.height) / 2)))
                    layer.alpha_composite(spare)
            else:
                if i.shadow:
                    d.text((px + k, round(y - clip[1] + step * k / 2) + k), value, font=f, fill=(0, 0, 0, color[3]), anchor="lm")
                d.text((px, round(y - clip[1] + step * k / 2)), value, font=f, fill=(own or color[:3]) + (color[3],), anchor="lm")
            x += w * i.scale
    base.paste(layer.convert("RGB"), clip[:2], layer.getchannel("A"))


def ellipsis(line, limit, name, size):
    out, used, dots = [], 0.0, width("...", name, size)
    for kind, value, color, w in line:
        if used + w + dots <= limit:
            out.append((kind, value, color, w))
            used += w
            continue
        if kind == "text":
            while value and used + width(value, name, size) + dots > limit:
                value = value[:-1]
            out.append((kind, value + "...", color, width(value + "...", name, size)))
        break
    return out


@functools.lru_cache(None)
def image(name):
    """A texture by its path, name or FileDataID; None (and noted) when the export lacks it."""
    path = str(name).replace("\\", "/").lower().removesuffix(".blp").rstrip("/")
    own = re.match(r"interface/addons/[^/]+/(.+)", path)
    if own:
        want = own.group(1).removesuffix(".tga") + ".tga"
        hits = [f for f in ROOT.rglob("*.tga") if f.relative_to(ROOT).as_posix().lower() == want]
    else:
        hits = [f for f in (ART / f"icons/{path.split('/')[-1]}.png", ART / f"{path}.png") if f.is_file()]
    if not hits:
        MISSING.add(str(name))
        return None
    return Image.open(hits[0]).convert("RGBA")


@functools.lru_cache(None)
def piece(name):
    """An atlas piece in its own pixels."""
    if name not in ATLAS:
        MISSING.add(f"atlas {name}")
        return None
    sheet, box, _ = ATLAS[name]
    src = image(f"interface/{sheet}")
    return src and src.crop(box)


def rgba(r, g, b, a):
    return tuple(max(0, min(255, round(v * 255))) for v in (r, g, b, a))


def blend(base, layer, x, y, clip, add=False):
    l, t, r, b = max(x, clip[0]), max(y, clip[1]), min(x + layer.width, clip[2]), min(y + layer.height, clip[3])
    if r <= l or b <= t:
        return
    part = layer.crop((l - x, t - y, r - x, b - y))
    rgb, alpha = part.convert("RGB"), part.getchannel("A")
    if add:  # light on top of what is there
        below = base.crop((l, t, r, b))
        rgb = ImageChops.add(below, ImageChops.multiply(rgb, Image.merge("RGB", [alpha] * 3)))
        alpha = None
    base.paste(rgb, (l, t), alpha)


def tinted(src, tint):
    out = ImageChops.multiply(src.convert("RGB"), Image.new("RGB", src.size, tint[:3]))
    out.putalpha(src.getchannel("A").point(lambda v: v * tint[3] // 255))
    return out


def texture(i, bw, bh):
    color = (i.r1, i.g1, i.b1, i.a)
    if i.gradient:
        # From the lower to the upper color, on a white texture.
        low, high = i.gradient[2], i.gradient[3]
        ramp = np.linspace(1, 0, bh)[:, None]
        rows = np.array([[low[k] for k in "rgba"]]) * (1 - ramp) + np.array([[high[k] for k in "rgba"]]) * ramp
        rows[:, 3] *= i.a
        return Image.fromarray(np.repeat((rows[:, None] * 255).round().astype("uint8"), bw, 1), "RGBA")
    if i.file is None and i.atlas is None:
        return Image.new("RGBA", (bw, bh), rgba(*color))
    if "statusbar" in str(i.file).lower():
        # The bar art of the game: the color, lighter on top.
        ramp = Image.linear_gradient("L").resize((bw, bh))
        light = Image.new("RGB", (bw, bh), rgba(*(min(1, v * 1.15) for v in color[:3]), 1)[:3])
        dark = Image.new("RGB", (bw, bh), rgba(*(v * 0.7 for v in color[:3]), 1)[:3])
        out = Image.composite(dark, light, ramp)
        out.putalpha(round(color[3] * 255))
        return out
    if str(i.file).lower().endswith("white8x8"):
        return Image.new("RGBA", (bw, bh), rgba(*color))
    src = piece(i.atlas) if i.atlas else image(i.file)
    if src is None:
        return None
    if i.coords:
        left, right, top, bottom = (i.coords[k] for k in (1, 2, 3, 4))
        src = src.crop((round(left * src.width), round(top * src.height), round(right * src.width), round(bottom * src.height)))
    src = src.resize((bw, bh), Image.LANCZOS)
    if i.rotation:
        src = src.rotate(math.degrees(i.rotation), Image.BICUBIC)
    if i.gray:
        src = Image.merge("RGBA", [src.convert("L")] * 3 + [src.getchannel("A")])
    return tinted(src, rgba(*color))


def tooltip_frame(bw, bh, bg, edge, zoom):
    """The nine pieces of the game's tooltip frame; the area behind them reaches under the border."""
    out = Image.new("RGBA", (bw, bh), (0, 0, 0, 0))
    d = max(1, round(7 * zoom))
    inner = max(1, round(3 * zoom))
    out.paste(rgba(*bg), (inner, inner, bw - inner, bh - inner))
    tint = rgba(*edge)

    def put(name, x, y, w, h, along=None):
        src = piece(name)
        if src is None or w <= 0 or h <= 0:
            return
        if along is None:
            tile = src.resize((w, h), Image.LANCZOS)
        else:
            step = max(1, round((src.width if along == "x" else src.height) * zoom))
            part = src.resize((step, h) if along == "x" else (w, step), Image.LANCZOS)
            tile = Image.new("RGBA", (w, h))
            for at in range(0, w if along == "x" else h, step):
                tile.paste(part, (at, 0) if along == "x" else (0, at))
        out.alpha_composite(tinted(tile, tint), (x, y))

    kit = "Tooltip-NineSlice-"
    put(f"_{kit}EdgeTop", d, 0, bw - 2 * d, d, "x")
    put(f"_{kit}EdgeBottom", d, bh - d, bw - 2 * d, d, "x")
    put(f"!{kit}EdgeLeft", 0, d, d, bh - 2 * d, "y")
    put(f"!{kit}EdgeRight", bw - d, d, d, bh - 2 * d, "y")
    put(f"{kit}CornerTopLeft", 0, 0, d, d)
    put(f"{kit}CornerTopRight", bw - d, 0, d, d)
    put(f"{kit}CornerBottomLeft", 0, bh - d, d, d)
    put(f"{kit}CornerBottomRight", bw - d, bh - d, d, d)
    return out


def paint(base, i):
    W, H = base.size
    c = i.clip
    clip = (max(0, round(c[1] * SCALE)), max(0, round(H - c[4] * SCALE)), min(W, round(c[3] * SCALE)), min(H, round(H - c[2] * SCALE)))
    if clip[2] <= clip[0] or clip[3] <= clip[1] or i.a <= 0:
        return
    if i.kind == "line":
        layer = Image.new("RGBA", base.size, (0, 0, 0, 0))
        d = ImageDraw.Draw(layer)
        a, b = (i.l * SCALE, H - i.b * SCALE), (i.r * SCALE, H - i.t * SCALE)
        w = max(1, round(i.width * SCALE))
        color = rgba(i.r1, i.g1, i.b1, i.a)
        d.line((a, b), fill=color, width=w)
        for x, y in (a, b):
            d.ellipse((x - w / 2, y - w / 2, x + w / 2, y + w / 2), fill=color)
        blend(base, layer, 0, 0, clip)
        return
    if i.kind == "text":
        text(base, i, clip)
        return
    box = [round(i.l * SCALE), round(H - i.t * SCALE), round(i.r * SCALE), round(H - i.b * SCALE)]
    bw, bh = box[2] - box[0], box[3] - box[1]
    if bw <= 0 or bh <= 0 or box[2] <= clip[0] or box[0] >= clip[2] or box[3] <= clip[1] or box[1] >= clip[3]:
        return
    if i.kind == "panel":
        bg, edge = ([c[k] for k in (1, 2, 3, 4)] for c in (i.bg, i.edge))
        bg[3], edge[3] = bg[3] * i.a, edge[3] * i.a
        if i.style == "tooltip":
            layer = tooltip_frame(bw, bh, bg, edge, SCALE * i.scale)
        else:
            layer = Image.new("RGBA", (bw, bh), rgba(*bg))
            ImageDraw.Draw(layer).rectangle((0, 0, bw - 1, bh - 1), outline=rgba(*edge), width=max(1, round(SCALE * i.scale)))
    else:
        layer = texture(i, bw, bh)
    if layer is not None:
        blend(base, layer, box[0], box[1], clip, i.add)
