"""The gallery around the painted interface: banner, titles, and what `store_images.py` does with its pictures."""
import argparse
import concurrent.futures
import io
import multiprocessing
import os
import sys
import urllib.request

import numpy as np
from PIL import Image, ImageChops, ImageDraw, ImageFilter, ImageFont

import paint
from scenery import scenery, shade, write

STORE = paint.ROOT / "docs/store"
UNITS = (1366, 768)  # the simulated screen
FULL = (UNITS[0] * paint.SCALE, UNITS[1] * paint.SCALE)
SIZE = (1600, 900)
BANNER = (1600, 400)
GOLD, PALE = (255, 214, 92), (232, 220, 200)
TITLE_FONT = "https://raw.githubusercontent.com/google/fonts/main/ofl/cinzel/Cinzel%5Bwght%5D.ttf"


def title_font(size):
    """Cinzel, under the SIL Open Font License. Only used for these pictures, not part of the addon."""
    path = paint.BUILD / "Cinzel.ttf"
    if not path.is_file():
        path.parent.mkdir(exist_ok=True)
        with urllib.request.urlopen(TITLE_FONT, timeout=60) as r:
            path.write_bytes(r.read())
    font = ImageFont.truetype(str(path), size)
    font.set_variation_by_axes([700])
    return font


def text_font(size):
    return ImageFont.truetype(str(paint.ART / "FRIZQT__.TTF"), size)


def banner(name, lines, logo, seed, moon, size=94):
    k = 2
    img = scenery((BANNER[0] * k, BANNER[1] * k), moon, seed=seed)
    shade(img, "left", 0.75, 0.75)
    logo = logo.convert("RGBA").resize((272 * k, 272 * k), Image.LANCZOS)
    mask = Image.new("L", logo.size, 0)
    ImageDraw.Draw(mask).rounded_rectangle((0, 0, logo.width - 1, logo.height - 1), radius=40 * k, fill=255)
    logo.putalpha(ImageChops.multiply(logo.getchannel("A"), mask))
    glow = Image.new("L", img.size, 0)
    glow.paste(logo.getchannel("A"), (72 * k, 68 * k))
    img.paste(Image.new("RGB", img.size, (0, 0, 0)), (0, 0), glow.filter(ImageFilter.GaussianBlur(14 * k)).point(lambda v: v * 7 // 10))
    img.paste(logo, (72 * k, 64 * k), logo)
    write(img, (392 * k, (98 + 94 - size) * k), name, title_font(size * k), GOLD, blur=10)
    for n, line in enumerate(lines):
        write(img, (396 * k, (228 + 48 * n) * k), line, text_font(34 * k), PALE)
    return img.resize(BANNER, Image.LANCZOS)


def picture(title, line, seed, moon, clients):
    """The interfaces of the clients, one over the other, on a landscape with a title."""
    base = scenery(FULL, moon, seed)
    shade(base, "top", 0.3, 0.8)
    for client in clients:
        client.render(base)
    img = base.resize(SIZE, Image.LANCZOS)
    write(img, (SIZE[0] // 2, 26), title, title_font(46), GOLD, anchor="ma")
    write(img, (SIZE[0] // 2, 88), line, text_font(23), PALE, anchor="ma")
    return img


def pack(img):
    out = io.BytesIO()
    img.save(out, "JPEG", quality=91, subsampling=0, optimize=True)
    return out.getvalue()


def differs(new, path):
    if not path.is_file():
        return True
    old = Image.open(path).convert("RGB")
    if old.size != new.size:
        return True
    # Compared after the same compression; single pixels and rounding do not count.
    packed = Image.open(io.BytesIO(pack(new))).convert("RGB")
    gap = np.asarray(ImageChops.difference(old, packed).convert("L"))
    return int((gap > 24).sum()) > 60


def paint_one(draw):
    """Runs in a process of its own: the picture and what its art lacked."""
    return draw().convert("RGB"), sorted(paint.MISSING)


def main(pictures):
    """`pictures`: file name without extension -> function that paints it."""
    ap = argparse.ArgumentParser()
    ap.add_argument("names", nargs="*", help="only these pictures")
    ap.add_argument("--check", action="store_true", help="only say which ones would change")
    args = ap.parse_args()
    if not (paint.ART / "FRIZQT__.TTF").is_file():
        sys.exit("build/gameart is missing: see docs/curseforge.md for what to export from the game.")
    if unknown := set(args.names) - set(pictures):
        sys.exit(f"no such picture: {', '.join(sorted(unknown))}")
    # Everything is painted first: with a piece missing, no file is touched.
    title_font(10)  # fetched once, before the processes need it
    todo = {name: draw for name, draw in pictures.items() if not args.names or name in args.names}
    workers = max(1, min(len(todo), (os.cpu_count() or 2) // 2))
    with concurrent.futures.ProcessPoolExecutor(workers, multiprocessing.get_context("fork")) as pool:
        done = dict(zip(todo, pool.map(paint_one, todo.values())))
    if missing := sorted({name for _, names in done.values() for name in names}):
        sys.exit(f"not in build/gameart, so nothing was written: {', '.join(missing)}")
    STORE.mkdir(parents=True, exist_ok=True)
    changed = []
    for name, (img, _) in done.items():
        path = STORE / f"{name}.jpg"
        if differs(img, path):
            changed.append(path.name)
            if not args.check:
                path.write_bytes(pack(img))
    if not args.names:
        changed += [f"{f.name} (no longer painted, delete it)" for f in sorted(STORE.glob("*.jpg")) if f.stem not in pictures]
    word = "would change" if args.check else "renewed"
    print(f"{word}: {', '.join(changed)}" if changed else "all pictures are up to date")
