import math
from pathlib import Path
import sys

from PIL import Image, ImageChops, ImageDraw, ImageFilter, ImageFont

OUTLINE = (62, 42, 26, 255)  # Warm storybook brown #3E2A1A
MASTER_SIZE = 1080

DENSITIES: dict[str, tuple[int, int]] = {
    "mdpi": (48, 108),
    "hdpi": (72, 162),
    "xhdpi": (96, 216),
    "xxhdpi": (144, 324),
    "xxxhdpi": (192, 432),
}


def _hex_points(cx: float, cy: float, r: float) -> list[tuple[float, float]]:
    pts: list[tuple[float, float]] = []
    for i in range(6):
        ang = math.radians(i * 60 - 90)
        pts.append((cx + math.cos(ang) * r, cy + math.sin(ang) * r))
    return pts


def _lerp_rgb(c1: tuple[int, int, int], c2: tuple[int, int, int], t: float) -> tuple[int, int, int]:
    t = max(0.0, min(1.0, t))
    return (
        int(c1[0] + (c2[0] - c1[0]) * t),
        int(c1[1] + (c2[1] - c1[1]) * t),
        int(c1[2] + (c2[2] - c1[2]) * t),
    )


def build_background() -> Image.Image:
    s = MASTER_SIZE
    bg = Image.new("RGBA", (s, s), (110, 198, 74, 255))
    d = ImageDraw.Draw(bg)

    # Rich storybook cel-art sky-to-polder meadow gradient
    sky_top = (68, 162, 240)
    sky_mid = (146, 218, 250)
    meadow_hi = (144, 224, 92)
    meadow_lo = (92, 184, 62)

    for y in range(s):
        frac = y / (s - 1)
        if frac < 0.50:
            col = _lerp_rgb(sky_top, sky_mid, frac / 0.50)
        elif frac < 0.58:
            col = _lerp_rgb(sky_mid, meadow_hi, (frac - 0.50) / 0.08)
        else:
            col = _lerp_rgb(meadow_hi, meadow_lo, (frac - 0.58) / 0.42)
        d.line([(0, y), (s, y)], fill=(*col, 255))

    # Top-left warm sunlit rays
    rays = Image.new("RGBA", (s, s), (0, 0, 0, 0))
    rd = ImageDraw.Draw(rays)
    origin = (140, 110)
    for a1, a2, alpha in ((12, 26, 65), (36, 52, 55), (62, 76, 45)):
        p1 = (origin[0] + math.cos(math.radians(a1)) * 1200, origin[1] + math.sin(math.radians(a1)) * 1200)
        p2 = (origin[0] + math.cos(math.radians(a2)) * 1200, origin[1] + math.sin(math.radians(a2)) * 1200)
        rd.polygon([origin, p1, p2], fill=(255, 248, 200, alpha))
    bg = Image.alpha_composite(bg, rays.filter(ImageFilter.GaussianBlur(radius=18)))

    # Rolling sunlit polder hills behind the emblem
    hills = Image.new("RGBA", (s, s), (0, 0, 0, 0))
    hd = ImageDraw.Draw(hills)
    hd.ellipse([-180, 560, 740, 1180], fill=(122, 210, 82, 255))
    hd.ellipse([360, 590, 1280, 1220], fill=(96, 188, 66, 255))
    hd.ellipse([-120, 720, 1220, 1340], fill=(82, 174, 56, 255))
    return Image.alpha_composite(bg, hills)


def _paint_hex_scene(size: int, cx: float, cy: float, inner_r: float) -> Image.Image:
    scene = Image.new("RGBA", (size, size), (0, 0, 0, 0))
    sd = ImageDraw.Draw(scene)

    # Interior sunlit sky + puffy stylized storybook cloud
    sd.rectangle([0, 0, size, int(cy + 40)], fill=(128, 212, 252, 255))
    sd.rectangle([0, 0, size, int(cy - 80)], fill=(96, 190, 246, 255))
    for ccx, ccy, cr in ((cx - 120, cy - 115, 42), (cx - 75, cy - 128, 52), (cx - 30, cy - 110, 38)):
        sd.ellipse([ccx - cr, ccy - cr, ccx + cr, ccy + cr], fill=(255, 253, 244, 240))

    # Distant bright emerald hill + sunlit main lawn
    sd.ellipse([cx - 320, cy - 35, cx + 190, cy + 280], fill=(128, 216, 86, 255))
    sd.ellipse([cx - 280, cy + 15, cx + 320, cy + 320], fill=(104, 196, 68, 255))

    # Sparkling diagonal Dutch canal sweeping bottom-left to right
    canal_pts = [
        (cx - 280, cy + 160),
        (cx - 80, cy + 95),
        (cx + 120, cy + 135),
        (cx + 280, cy + 92),
        (cx + 280, cy + 280),
        (cx - 280, cy + 280),
    ]
    sd.polygon(canal_pts, fill=(46, 152, 232, 255))
    sd.line(
        [(cx - 270, cy + 168), (cx - 75, cy + 106), (cx + 120, cy + 144), (cx + 270, cy + 102)],
        fill=(240, 224, 174, 255),
        width=16,
    )
    sd.line(
        [(cx - 170, cy + 188), (cx - 40, cy + 150), (cx + 130, cy + 178), (cx + 235, cy + 152)],
        fill=(146, 232, 255, 240),
        width=10,
    )

    # Back-left Cobalt Watchtower landmark
    tx0, tx1, ty_top, ty_bot = cx - 155, cx - 55, cy - 115, cy + 70
    tower = [(tx0 + 8, ty_top), (tx1 - 8, ty_top), (tx1, ty_bot), (tx0, ty_bot)]
    sd.polygon(tower, fill=(224, 214, 192, 255))
    sd.polygon([(tx0 + 8, ty_top), (cx - 105, ty_top), (cx - 105, ty_bot), (tx0, ty_bot)], fill=(248, 242, 226, 255))
    sd.line(tower + [tower[0]], fill=OUTLINE, width=9)
    sd.rectangle([tx0 - 6, ty_top - 16, tx1 + 6, ty_top + 12], fill=(166, 108, 56, 255), outline=OUTLINE, width=7)
    spire = [(tx0 - 20, ty_top - 14), (tx1 + 20, ty_top - 14), (cx - 105, ty_top - 104)]
    sd.polygon(spire, fill=(36, 108, 224, 255))
    sd.polygon([(tx0 - 20, ty_top - 14), (cx - 105, ty_top - 14), (cx - 105, ty_top - 104)], fill=(104, 168, 255, 255))
    sd.line(spire + [spire[0]], fill=OUTLINE, width=9)
    sd.line([(cx - 105, ty_top - 104), (cx - 105, ty_top - 128)], fill=OUTLINE, width=6)
    sd.polygon([(cx - 105, ty_top - 128), (cx - 56, ty_top - 114), (cx - 105, ty_top - 100)], fill=(255, 212, 72, 255), outline=OUTLINE)

    # Front-right Warm Home Hut landmark
    hx0, hx1, hy_top, hy_bot = cx - 35, cx + 155, cy - 12, cy + 114
    sd.rectangle([hx0, hy_top, hx1, hy_bot], fill=(228, 212, 182, 255), outline=OUTLINE, width=9)
    sd.rectangle([hx0, hy_top, (hx0 + hx1) / 2, hy_bot], fill=(248, 238, 216, 255))
    sd.line([(hx0, hy_top), (hx1, hy_top), (hx1, hy_bot), (hx0, hy_bot), (hx0, hy_top)], fill=OUTLINE, width=9)
    # Chimney
    sd.rectangle([cx + 95, hy_top - 96, cx + 130, hy_top - 12], fill=(186, 180, 168, 255), outline=OUTLINE, width=7)
    sd.ellipse([cx + 108, hy_top - 130, cx + 132, hy_top - 106], fill=(255, 255, 255, 235), outline=OUTLINE, width=5)
    # Door + glowing golden hearth window
    sd.rounded_rectangle([hx0 + 22, hy_top + 42, hx0 + 74, hy_bot], radius=18, fill=(134, 82, 40, 255), outline=OUTLINE, width=7)
    sd.rectangle([hx0 + 106, hy_top + 34, hx0 + 154, hy_top + 78], fill=(255, 226, 82, 255), outline=OUTLINE, width=6)
    # Steep golden thatched roof
    hut_roof = [(hx0 - 30, hy_top + 8), (hx1 + 30, hy_top + 8), ((hx0 + hx1) / 2, hy_top - 118)]
    sd.polygon(hut_roof, fill=(210, 144, 34, 255))
    sd.polygon([(hx0 - 30, hy_top + 8), ((hx0 + hx1) / 2, hy_top + 8), ((hx0 + hx1) / 2, hy_top - 118)], fill=(246, 194, 70, 255))
    sd.line(hut_roof + [hut_roof[0]], fill=OUTLINE, width=9)

    mask = Image.new("L", (size, size), 0)
    ImageDraw.Draw(mask).polygon(_hex_points(cx, cy, inner_r), fill=255)
    clipped = Image.new("RGBA", (size, size), (0, 0, 0, 0))
    clipped.paste(scene, (0, 0), mask)
    return clipped


def _draw_four_point_star(d: ImageDraw.ImageDraw, cx: float, cy: float, outer_r: float, inner_r: float, fill: tuple[int, int, int, int]) -> None:
    pts: list[tuple[float, float]] = []
    for i in range(8):
        ang = math.radians(i * 45 - 90)
        r = outer_r if i % 2 == 0 else inner_r
        pts.append((cx + math.cos(ang) * r, cy + math.sin(ang) * r))
    d.polygon(pts, fill=fill)
    d.line(pts + [pts[0]], fill=OUTLINE, width=8)


def build_foreground() -> Image.Image:
    s = MASTER_SIZE
    cx, cy = 540.0, 566.0
    outer_r = 276.0
    mid_r = 250.0
    inner_r = 236.0

    # Soft emblem drop shadow inside safe zone
    sh = Image.new("RGBA", (s, s), (0, 0, 0, 0))
    sd = ImageDraw.Draw(sh)
    sd.polygon(_hex_points(cx, cy + 20, outer_r + 12), fill=(26, 20, 12, 145))
    sh = sh.filter(ImageFilter.GaussianBlur(radius=18))

    # Golden beveled hex frame
    frame = Image.new("RGBA", (s, s), (0, 0, 0, 0))
    fd = ImageDraw.Draw(frame)
    outer_pts = _hex_points(cx, cy, outer_r)
    fd.polygon(outer_pts, fill=(244, 180, 26, 255))
    # Sunlit left-top highlight bevel facets
    fd.polygon([outer_pts[0], outer_pts[5], outer_pts[4], (cx, cy)], fill=(255, 224, 96, 255))
    fd.line(outer_pts + [outer_pts[0]], fill=OUTLINE, width=12)

    mid_pts = _hex_points(cx, cy, mid_r)
    fd.polygon(mid_pts, fill=(255, 253, 244, 255))
    fd.line(mid_pts + [mid_pts[0]], fill=OUTLINE, width=7)

    scene = _paint_hex_scene(s, cx, cy, inner_r)
    fg = Image.alpha_composite(sh, frame)
    fg = Image.alpha_composite(fg, scene)

    # Crisp dark inner lip + golden 4-point compass star crowning the top vertex
    overlay = Image.new("RGBA", (s, s), (0, 0, 0, 0))
    od = ImageDraw.Draw(overlay)
    inner_pts = _hex_points(cx, cy, inner_r)
    od.line(inner_pts + [inner_pts[0]], fill=OUTLINE, width=7)

    star_cy = cy - outer_r - 2  # ~288 -> top tip at ~208 inside safe zone!
    _draw_four_point_star(od, cx, star_cy, outer_r=78.0, inner_r=26.0, fill=(255, 218, 72, 255))
    od.ellipse([cx - 12, star_cy - 12, cx + 12, star_cy + 12], fill=(255, 253, 244, 255), outline=OUTLINE, width=4)

    return Image.alpha_composite(fg, overlay)


def build_monochrome() -> Image.Image:
    s = MASTER_SIZE
    cx, cy = 540.0, 566.0
    mono = Image.new("RGBA", (s, s), (0, 0, 0, 0))
    d = ImageDraw.Draw(mono)

    # Outer hex ring stencil in solid white
    d.polygon(_hex_points(cx, cy, 272.0), fill=(255, 255, 255, 255))
    cut = Image.new("L", (s, s), 255)
    ImageDraw.Draw(cut).polygon(_hex_points(cx, cy, 234.0), fill=0)
    r_ch, g_ch, b_ch, a_ch = mono.split()
    a_ch = ImageChops.multiply(a_ch, cut)
    mono = Image.merge("RGBA", (r_ch, g_ch, b_ch, a_ch))
    d = ImageDraw.Draw(mono)

    # Crisp white landmarks & top compass star inside the hex frame
    d.polygon([(cx - 150, cy + 72), (cx - 60, cy + 72), (cx - 66, cy - 110), (cx - 144, cy - 110)], fill=(255, 255, 255, 255))
    d.polygon([(cx - 166, cy - 112), (cx - 44, cy - 112), (cx - 105, cy - 194)], fill=(255, 255, 255, 255))

    d.rectangle([cx - 26, cy - 8, cx + 148, cy + 112], fill=(255, 255, 255, 255))
    d.polygon([(cx - 50, cy - 4), (cx + 172, cy - 4), (cx + 61, cy - 118)], fill=(255, 255, 255, 255))

    star_pts: list[tuple[float, float]] = []
    star_cy = cy - 278.0
    for i in range(8):
        ang = math.radians(i * 45 - 90)
        r = 76.0 if i % 2 == 0 else 25.0
        star_pts.append((cx + math.cos(ang) * r, star_cy + math.sin(ang) * r))
    d.polygon(star_pts, fill=(255, 255, 255, 255))
    return mono


def _composite_clipped(bg: Image.Image, fg: Image.Image, mask_kind: str) -> Image.Image:
    # Crop adaptive center (~72/108) to match standard launcher icon framing
    s = MASTER_SIZE
    margin = int(s * 18 / 108)
    full = Image.alpha_composite(bg, fg).crop((margin, margin, s - margin, s - margin)).resize((s, s), Image.Resampling.LANCZOS)
    mask = Image.new("L", (s, s), 0)
    md = ImageDraw.Draw(mask)
    pad = 44
    if mask_kind == "circle":
        md.ellipse([pad, pad, s - pad, s - pad], fill=255)
    elif mask_kind == "squircle":
        md.rounded_rectangle([pad, pad, s - pad, s - pad], radius=340, fill=255)
    else:
        md.rounded_rectangle([pad, pad, s - pad, s - pad], radius=220, fill=255)

    out = Image.new("RGBA", (s, s), (0, 0, 0, 0))
    out.paste(full, (0, 0), mask)
    return out


def build_preview_sheet(
    bg: Image.Image,
    fg: Image.Image,
    mono: Image.Image,
    out_path: Path,
) -> None:
    w, h = 1120, 360
    sheet = Image.new("RGB", (w, h), (247, 239, 218))
    d = ImageDraw.Draw(sheet)
    try:
        font_title = ImageFont.truetype("/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf", 22)
        font_lbl = ImageFont.truetype("/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf", 16)
    except OSError:
        font_title = ImageFont.load_default()
        font_lbl = ImageFont.load_default()

    d.rectangle([0, 0, w, 58], fill=(62, 42, 26))
    d.text((24, 16), "CivGeo - Adaptive Launcher Icon Preview (Circle / Squircle / Rounded / Monochrome)", fill=(255, 248, 224), font=font_title)

    cards = [
        ("Circle Mask", _composite_clipped(bg, fg, "circle")),
        ("Squircle Mask", _composite_clipped(bg, fg, "squircle")),
        ("Rounded Square", _composite_clipped(bg, fg, "rounded")),
        ("Themed Monochrome", None),
    ]
    for idx, (label, img) in enumerate(cards):
        cx = 28 + idx * 270
        cy = 82
        d.rounded_rectangle([cx, cy, cx + 244, cy + 250], radius=16, fill=(255, 251, 242), outline=(141, 123, 101), width=2)
        if img is None:
            # Preview Android 13+ themed icon on muted sage/teal wallpaper pill
            themed = Image.new("RGBA", (220, 220), (0, 0, 0, 0))
            ImageDraw.Draw(themed).ellipse([10, 10, 210, 210], fill=(44, 104, 72, 255))
            margin = int(MASTER_SIZE * 18 / 108)
            m_crop = mono.crop((margin, margin, MASTER_SIZE - margin, MASTER_SIZE - margin)).resize((220, 220), Image.Resampling.LANCZOS)
            tinted = Image.new("RGBA", (220, 220), (208, 244, 216, 255))
            themed.paste(tinted, (0, 0), m_crop.getchannel("A"))
            thumb = themed.resize((184, 184), Image.Resampling.LANCZOS)
        else:
            thumb = img.resize((184, 184), Image.Resampling.LANCZOS)
        sheet.paste(thumb, (cx + 30, cy + 16), thumb)
        d.text((cx + 36, cy + 214), label, fill=(36, 30, 24), font=font_lbl)

    out_path.parent.mkdir(parents=True, exist_ok=True)
    sheet.save(out_path, format="PNG", optimize=True)
    print(f"Saved preview {out_path}")


def main(res_dir: Path, preview_path: Path) -> None:
    bg = build_background()
    fg = build_foreground()
    mono = build_monochrome()
    legacy_square = _composite_clipped(bg, fg, "rounded")
    legacy_round = _composite_clipped(bg, fg, "circle")

    for density, (legacy_px, adaptive_px) in DENSITIES.items():
        d_dir = res_dir / f"mipmap-{density}"
        d_dir.mkdir(parents=True, exist_ok=True)
        bg.resize((adaptive_px, adaptive_px), Image.Resampling.LANCZOS).save(d_dir / "ic_launcher_background.png", format="PNG")
        fg.resize((adaptive_px, adaptive_px), Image.Resampling.LANCZOS).save(d_dir / "ic_launcher_foreground.png", format="PNG")
        mono.resize((adaptive_px, adaptive_px), Image.Resampling.LANCZOS).save(d_dir / "ic_launcher_monochrome.png", format="PNG")
        legacy_square.resize((legacy_px, legacy_px), Image.Resampling.LANCZOS).save(d_dir / "ic_launcher.png", format="PNG")
        legacy_round.resize((legacy_px, legacy_px), Image.Resampling.LANCZOS).save(d_dir / "ic_launcher_round.png", format="PNG")

    build_preview_sheet(bg, fg, mono, preview_path)
    print(f"Generated adaptive + legacy launcher icons across {len(DENSITIES)} densities in {res_dir}")


if __name__ == "__main__":
    res = Path(sys.argv[1]) if len(sys.argv) > 1 else Path("android/app/src/main/res")
    preview = Path(sys.argv[2]) if len(sys.argv) > 2 else Path("docs/art/launcher_icon_preview.png")
    main(res, preview)
