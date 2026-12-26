"""Generate reversible Christmas-decorated storybook cel-art sprite variants (xmas_*.png).

Reads existing 256x256 RGBA PNGs without modifying any original file and writes
decorated variants to the output directory with crisp #3E2A1A outlines, cel snow,
icicles, warm fairy lights, ornaments, wreaths, and a gift-wrapped treasure chest.
"""

from pathlib import Path
import random
import sys

import numpy as np
from PIL import Image, ImageDraw, ImageFilter

OUTLINE = (62, 42, 26, 255)
SNOW_TOP = (250, 253, 255, 255)
SNOW_SHADOW = (206, 228, 244, 255)
SNOW_GLOW = (232, 244, 255, 190)
ICICLE = (190, 234, 252, 235)
WARM_LIGHT = (255, 230, 120, 255)
WARM_HALO = (255, 210, 88, 125)
RED_ORN = (224, 52, 58, 255)
GOLD_ORN = (255, 212, 72, 255)
CYAN_ORN = (92, 224, 255, 255)
PINE_WREATH = (36, 134, 56, 255)


def _find_top_edge(alpha: np.ndarray, x0: int, x1: int) -> list[tuple[int, int]]:
    pts: list[tuple[int, int]] = []
    h, w = alpha.shape
    for x in range(max(0, x0), min(w, x1)):
        col = alpha[:, x]
        ys = np.where(col > 180)[0]
        if len(ys) > 0:
            pts.append((x, int(ys[0])))
    return pts


def _apply_snow_cap(img: Image.Image, thickness: int = 8, start_frac: float = 0.08, end_frac: float = 0.92, icicles: bool = True, seed: int = 7) -> Image.Image:
    """Layer a cel-shaded snow blanket and optional icicles along the upper silhouette of opaque pixels."""
    arr = np.asarray(img.convert("RGBA"), dtype=np.uint8)
    alpha = arr[:, :, 3]
    h, w = alpha.shape
    # Avoid painting snow on the outermost sticker rim by checking slightly darker interior pixels.
    r, g, b = arr[:, :, 0].astype(int), arr[:, :, 1].astype(int), arr[:, :, 2].astype(int)
    is_rim = (r > 246) & (g > 244) & (b > 232) & (alpha > 200)
    interior = np.where((alpha > 190) & (~is_rim), 255, 0).astype(np.uint8)

    ys_all, xs_all = np.where(interior > 0)
    if len(xs_all) == 0:
        return img.copy()
    x_min, x_max = int(xs_all.min()), int(xs_all.max())
    span = max(1, x_max - x_min)
    x0 = x_min + int(span * start_frac)
    x1 = x_min + int(span * end_frac)
    top_pts = _find_top_edge(interior, x0, x1)
    if len(top_pts) < 6:
        return img.copy()

    out = img.convert("RGBA").copy()
    snow_layer = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    sd = ImageDraw.Draw(snow_layer)
    rng = random.Random(seed)

    # Smooth ridge heights and draw plump snow puffs strictly along the upper slope.
    y_min_global = int(ys_all.min())
    y_max_global = int(ys_all.max())
    max_snow_y = y_min_global + int((y_max_global - y_min_global) * 0.46)

    for i in range(0, len(top_pts), 4):
        x, y = top_pts[i]
        if y > max_snow_y:
            continue
        rad = max(3, int(thickness * rng.uniform(0.75, 1.15)))
        # Subtle ice-blue underside shadow + bright white sunlit cap
        sd.ellipse([x - rad, y - rad // 2 + 2, x + rad, y + rad + 2], fill=SNOW_SHADOW)
        sd.ellipse([x - rad, y - rad // 2, x + rad, y + rad - 1], fill=SNOW_TOP)

    if icicles:
        for i in range(8, len(top_pts) - 8, max(12, len(top_pts) // 9)):
            x, y = top_pts[i]
            if y > max_snow_y:
                continue
            ilen = rng.randint(5, 11)
            sd.polygon([(x - 2, y + thickness // 2), (x + 2, y + thickness // 2), (x, y + thickness // 2 + ilen)], fill=ICICLE)

    return Image.alpha_composite(out, snow_layer)


def _draw_star(d: ImageDraw.ImageDraw, cx: int, cy: int, outer_r: int, fill=GOLD_ORN) -> None:
    import math
    pts = []
    for i in range(10):
        ang = math.radians(i * 36 - 90)
        rad = outer_r if i % 2 == 0 else max(3, int(outer_r * 0.44))
        pts.append((cx + math.cos(ang) * rad, cy + math.sin(ang) * rad))
    d.polygon(pts, fill=fill, outline=OUTLINE)


def _draw_wreath(d: ImageDraw.ImageDraw, cx: int, cy: int, r: int = 11) -> None:
    d.ellipse([cx - r, cy - r, cx + r, cy + r], fill=PINE_WREATH, outline=OUTLINE, width=2)
    inner = max(3, r // 2)
    d.ellipse([cx - inner, cy - inner, cx + inner, cy + inner], fill=(0, 0, 0, 0))
    # Tiny red bow on top + holly berries
    d.ellipse([cx - r + 2, cy - 2, cx - r + 6, cy + 2], fill=RED_ORN)
    d.ellipse([cx + r - 6, cy - 2, cx + r - 2, cy + 2], fill=RED_ORN)
    d.ellipse([cx - 2, cy + r - 5, cx + 2, cy + r - 1], fill=GOLD_ORN)
    d.polygon([(cx - 6, cy - r - 2), (cx, cy - r + 3), (cx - 6, cy - r + 6)], fill=RED_ORN, outline=OUTLINE)
    d.polygon([(cx + 6, cy - r - 2), (cx, cy - r + 3), (cx + 6, cy - r + 6)], fill=RED_ORN, outline=OUTLINE)


def _draw_fairy_lights(d: ImageDraw.ImageDraw, pts: list[tuple[int, int]], glow: Image.Image) -> None:
    if len(pts) < 2:
        return
    gd = ImageDraw.Draw(glow)
    d.line(pts, fill=(44, 68, 42, 220), width=2)
    colors = [WARM_LIGHT, RED_ORN, GOLD_ORN, CYAN_ORN]
    for i, (x, y) in enumerate(pts):
        col = colors[i % len(colors)]
        gd.ellipse([x - 7, y - 7, x + 7, y + 7], fill=(col[0], col[1], col[2], 120))
        d.ellipse([x - 3, y - 3, x + 3, y + 3], fill=col, outline=OUTLINE, width=1)


def _find_interior_bbox(img: Image.Image) -> tuple[int, int, int, int]:
    arr = np.asarray(img.convert("RGBA"), dtype=np.uint8)
    alpha = arr[:, :, 3]
    r, g, b = arr[:, :, 0].astype(int), arr[:, :, 1].astype(int), arr[:, :, 2].astype(int)
    is_rim = (r > 246) & (g > 244) & (b > 232) & (alpha > 200)
    ys, xs = np.where((alpha > 190) & (~is_rim))
    if len(xs) == 0:
        return (64, 64, 192, 192)
    return int(xs.min()), int(ys.min()), int(xs.max()), int(ys.max())


def _decorate_tree(img: Image.Image, is_pine: bool, seed: int) -> Image.Image:
    out = _apply_snow_cap(img, thickness=9 if is_pine else 10, start_frac=0.10, end_frac=0.90, icicles=False, seed=seed)
    x0, y0, x1, y1 = _find_interior_bbox(img)
    cx = (x0 + x1) // 2
    w, h = out.size
    overlay = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    glow = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    d = ImageDraw.Draw(overlay)
    gd = ImageDraw.Draw(glow)

    span_w = max(20, x1 - x0)
    span_h = max(20, y1 - y0)

    # Diagonal fairy-light garlands
    row1 = [
        (cx - int(span_w * 0.24), y0 + int(span_h * 0.28)),
        (cx, y0 + int(span_h * 0.34)),
        (cx + int(span_w * 0.24), y0 + int(span_h * 0.26)),
    ]
    row2 = [
        (cx - int(span_w * 0.34), y0 + int(span_h * 0.50)),
        (cx - int(span_w * 0.10), y0 + int(span_h * 0.56)),
        (cx + int(span_w * 0.14), y0 + int(span_h * 0.54)),
        (cx + int(span_w * 0.34), y0 + int(span_h * 0.46)),
    ]
    _draw_fairy_lights(d, row1, glow)
    _draw_fairy_lights(d, row2, glow)

    # Ornaments scattered cleanly inside the canopy
    orns = [
        (cx - int(span_w * 0.18), y0 + int(span_h * 0.40), RED_ORN),
        (cx + int(span_w * 0.16), y0 + int(span_h * 0.38), GOLD_ORN),
        (cx - int(span_w * 0.04), y0 + int(span_h * 0.24), RED_ORN),
        (cx + int(span_w * 0.22), y0 + int(span_h * 0.60), RED_ORN),
        (cx - int(span_w * 0.24), y0 + int(span_h * 0.62), GOLD_ORN),
        (cx, y0 + int(span_h * 0.66), CYAN_ORN),
    ]
    for ox, oy, col in orns:
        gd.ellipse([ox - 7, oy - 7, ox + 7, oy + 7], fill=(col[0], col[1], col[2], 95))
        d.ellipse([ox - 5, oy - 5, ox + 5, oy + 5], fill=col, outline=OUTLINE, width=2)
        d.ellipse([ox - 3, oy - 3, ox - 1, oy - 1], fill=(255, 255, 255, 220))

    if is_pine:
        sy = max(18, y0 - 2)
        gd.ellipse([cx - 18, sy - 18, cx + 18, sy + 18], fill=WARM_HALO)
        _draw_star(d, cx, sy, 14, GOLD_ORN)

    glow = glow.filter(ImageFilter.GaussianBlur(radius=4))
    out = Image.alpha_composite(out, glow)
    return Image.alpha_composite(out, overlay)


def _decorate_building(img: Image.Image, seed: int, wreath: bool = True, lights: bool = True, snow_thick: int = 8) -> Image.Image:
    out = _apply_snow_cap(img, thickness=snow_thick, start_frac=0.08, end_frac=0.92, icicles=True, seed=seed)
    x0, y0, x1, y1 = _find_interior_bbox(img)
    cx = (x0 + x1) // 2
    span_w = max(20, x1 - x0)
    span_h = max(20, y1 - y0)

    w, h = out.size
    overlay = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    glow = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    d = ImageDraw.Draw(overlay)
    gd = ImageDraw.Draw(glow)

    if lights:
        eave_y = y0 + int(span_h * 0.44)
        lpts = [
            (cx - int(span_w * 0.34), eave_y),
            (cx - int(span_w * 0.17), eave_y + 6),
            (cx, eave_y + 8),
            (cx + int(span_w * 0.17), eave_y + 6),
            (cx + int(span_w * 0.34), eave_y),
        ]
        _draw_fairy_lights(d, lpts, glow)

    if wreath:
        wy = y0 + int(span_h * 0.66)
        _draw_wreath(d, cx, wy, max(8, min(13, span_w // 12)))

    # Soft warm golden holiday window glow pockets
    for sx in (-0.22, 0.22):
        wx = cx + int(span_w * sx)
        wy = y0 + int(span_h * 0.64)
        gd.ellipse([wx - 12, wy - 12, wx + 12, wy + 12], fill=(255, 218, 92, 90))

    glow = glow.filter(ImageFilter.GaussianBlur(radius=4))
    out = Image.alpha_composite(out, glow)
    return Image.alpha_composite(out, overlay)


def _decorate_bush(img: Image.Image, seed: int) -> Image.Image:
    out = _apply_snow_cap(img, thickness=9, start_frac=0.10, end_frac=0.90, icicles=False, seed=seed)
    x0, y0, x1, y1 = _find_interior_bbox(img)
    cx, cy = (x0 + x1) // 2, (y0 + y1) // 2
    overlay = Image.new("RGBA", out.size, (0, 0, 0, 0))
    d = ImageDraw.Draw(overlay)
    for dx, dy in ((-14, 4), (12, -2), (2, 12)):
        d.ellipse([cx + dx - 4, cy + dy - 4, cx + dx + 4, cy + dy + 4], fill=RED_ORN, outline=OUTLINE, width=1)
    return Image.alpha_composite(out, overlay)


def _draw_gift_chest() -> Image.Image:
    """Festive crimson-and-gold gift-wrapped Treasure Chest (replaces relic_treasure_chest)."""
    canvas = Image.new("RGBA", (512, 512), (0, 0, 0, 0))
    sh = Image.new("RGBA", (512, 512), (0, 0, 0, 0))
    sd = ImageDraw.Draw(sh)
    sd.ellipse([104, 368, 408, 444], fill=(24, 18, 12, 160))
    sh = sh.filter(ImageFilter.GaussianBlur(radius=9))
    canvas = Image.alpha_composite(canvas, sh)

    fg = Image.new("RGBA", (512, 512), (0, 0, 0, 0))
    d = ImageDraw.Draw(fg)
    # Soft warm golden halo
    glow = Image.new("RGBA", (512, 512), (0, 0, 0, 0))
    gd = ImageDraw.Draw(glow)
    gd.ellipse([86, 110, 426, 420], fill=(255, 224, 112, 110))
    glow = glow.filter(ImageFilter.GaussianBlur(radius=20))
    canvas = Image.alpha_composite(canvas, glow)

    # Cream sticker rim backing
    d.rounded_rectangle([118, 198, 394, 412], radius=28, fill=(255, 253, 244, 255))
    d.rounded_rectangle([104, 164, 408, 256], radius=28, fill=(255, 253, 244, 255))

    # Gift body (royal crimson)
    d.rounded_rectangle([130, 218, 382, 398], radius=20, fill=(214, 42, 52, 255), outline=OUTLINE, width=10)
    # Sunlit left side highlight
    d.rounded_rectangle([140, 228, 232, 388], radius=12, fill=(238, 72, 78, 255))
    # Lid (festive crimson overhang)
    d.rounded_rectangle([116, 176, 396, 244], radius=18, fill=(228, 54, 62, 255), outline=OUTLINE, width=10)
    d.rounded_rectangle([126, 186, 246, 232], radius=10, fill=(250, 96, 98, 255))

    # Gold satin ribbons (vertical + horizontal cross)
    d.rectangle([232, 178, 280, 396], fill=(255, 212, 72, 255), outline=OUTLINE, width=7)
    d.rectangle([132, 294, 380, 336], fill=(255, 212, 72, 255), outline=OUTLINE, width=7)
    d.rectangle([238, 184, 260, 390], fill=(255, 242, 164, 255))

    # Big festive ribbon bow on top
    left_loop = [(256, 176), (178, 114), (154, 168), (226, 184)]
    right_loop = [(256, 176), (334, 114), (358, 168), (286, 184)]
    d.polygon(left_loop, fill=(255, 212, 72, 255))
    d.line(left_loop + [left_loop[0]], fill=OUTLINE, width=9)
    d.polygon(right_loop, fill=(255, 212, 72, 255))
    d.line(right_loop + [right_loop[0]], fill=OUTLINE, width=9)
    d.ellipse([228, 146, 284, 202], fill=(255, 232, 118, 255), outline=OUTLINE, width=9)

    # Snow speckles + sparkles
    for sx, sy, sr in ((108, 134, 10), (404, 154, 12), (412, 286, 9), (98, 300, 8)):
        d.ellipse([sx - sr, sy - sr, sx + sr, sy + sr], fill=(250, 253, 255, 255), outline=(170, 204, 228, 255), width=3)

    canvas = Image.alpha_composite(canvas, fg)
    return canvas.resize((256, 256), Image.Resampling.LANCZOS)


def main(sprites_dir: Path) -> None:
    if not sprites_dir.is_dir():
        raise SystemExit(f"Sprites directory not found: {sprites_dir}")

    trees = [
        ("res_tree_pine", True, 11),
        ("res_tree_oak", False, 12),
    ]
    for name, is_pine, seed in trees:
        src = sprites_dir / f"{name}.png"
        if src.exists():
            _decorate_tree(Image.open(src), is_pine, seed).save(sprites_dir / f"xmas_{name}.png", format="PNG")
            print(f"Generated xmas_{name}.png")

    buildings = [
        ("tile_house_red", 21, True, True, 8),
        ("tile_house_blue", 22, True, True, 8),
        ("tile_house_ochre", 23, True, True, 8),
        ("tile_bldg_academy", 24, True, True, 8),
        ("tile_bldg_church", 25, True, False, 8),
        ("tile_bldg_townhall", 26, True, True, 8),
        ("tile_bldg_market", 27, True, True, 8),
        ("tile_bldg_farm", 28, True, False, 8),
        ("struct_hut", 31, True, True, 8),
        ("struct_hut_lv2", 32, True, True, 8),
        ("struct_hut_lv3", 33, True, True, 9),
        ("struct_hut_lv4", 34, True, True, 9),
        ("struct_farm", 35, True, False, 8),
        ("struct_farm_lv2", 36, True, True, 8),
        ("struct_market", 37, True, True, 8),
        ("struct_watchtower", 38, False, True, 8),
        ("struct_watchtower_lv2", 39, True, True, 8),
        ("struct_outpost", 40, True, True, 8),
        ("struct_outpost_lv2", 41, True, True, 8),
        ("struct_monument", 42, False, True, 7),
        ("struct_monument_lv2", 43, True, True, 8),
        ("struct_warehouse_lv1", 44, True, True, 8),
        ("struct_warehouse_lv2", 45, True, True, 9),
    ]
    for name, seed, wreath, lights, sthick in buildings:
        src = sprites_dir / f"{name}.png"
        if src.exists():
            _decorate_building(Image.open(src), seed, wreath=wreath, lights=lights, snow_thick=sthick).save(
                sprites_dir / f"xmas_{name}.png", format="PNG"
            )
            print(f"Generated xmas_{name}.png")

    bush_src = sprites_dir / "tile_bush_round.png"
    if bush_src.exists():
        _decorate_bush(Image.open(bush_src), 51).save(sprites_dir / "xmas_tile_bush_round.png", format="PNG")
        print("Generated xmas_tile_bush_round.png")

    _draw_gift_chest().save(sprites_dir / "xmas_relic_treasure_chest.png", format="PNG")
    print("Generated xmas_relic_treasure_chest.png")


if __name__ == "__main__":
    main(Path(sys.argv[1]))
