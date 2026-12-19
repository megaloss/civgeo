"""Generate seamless atmospheric Fog of War cloud textures for CivGeo."""

from pathlib import Path
import random

from PIL import Image, ImageChops, ImageDraw, ImageFilter


def _tile_3x3(img: Image.Image) -> Image.Image:
    w, h = img.size
    tiled = Image.new(img.mode, (w * 3, h * 3))
    for gy in range(3):
        for gx in range(3):
            tiled.paste(img, (gx * w, gy * h))
    return tiled


def _periodic_noise_layer(size: int, grid: int, seed: int) -> Image.Image:
    rng = random.Random(seed)
    coarse = Image.new("L", (grid, grid))
    coarse.putdata([rng.randint(0, 255) for _ in range(grid * grid)])
    # Tile 3x3 before upscaling so boundary derivatives match across wrap edges.
    tiled = _tile_3x3(coarse).resize((size * 3, size * 3), Image.Resampling.BICUBIC)
    return tiled.crop((size, size, size * 2, size * 2))


def _paint_wrapped_puffs(
    size: int,
    count: int,
    r_min: int,
    r_max: int,
    blur_radius: float,
    seed: int,
) -> Image.Image:
    rng = random.Random(seed)
    layer = Image.new("L", (size, size), 0)
    d = ImageDraw.Draw(layer)
    for _ in range(count):
        cx = rng.uniform(0, size)
        cy = rng.uniform(0, size)
        rx = rng.uniform(r_min, r_max)
        ry = rng.uniform(r_min * 0.72, r_max * 0.95)
        val = rng.randint(120, 245)
        for ox in (-size, 0, size):
            for oy in (-size, 0, size):
                if -r_max <= cx + ox <= size + r_max and -r_max <= cy + oy <= size + r_max:
                    d.ellipse([cx + ox - rx, cy + oy - ry, cx + ox + rx, cy + oy + ry], fill=val)
    tiled = _tile_3x3(layer).filter(ImageFilter.GaussianBlur(radius=blur_radius))
    return tiled.crop((size, size, size * 2, size * 2))


def generate_fog_canvas(out_path: Path, size: int = 512) -> None:
    n_low = _periodic_noise_layer(size, grid=4, seed=101)
    n_mid = _periodic_noise_layer(size, grid=9, seed=202)
    n_fine = _periodic_noise_layer(size, grid=18, seed=303)
    puffs = _paint_wrapped_puffs(size, count=26, r_min=28, r_max=74, blur_radius=16.0, seed=404)

    # Blend isotropic multi-scale fields so large-scale tonal drift never forms stripes.
    field = ImageChops.blend(n_low, n_mid, 0.45)
    field = ImageChops.blend(field, n_fine, 0.25)
    field = ImageChops.blend(field, puffs, 0.30)

    # Map grayscale field [0..255] onto warm parchment cloud palette (#C6BCAA -> #EDE7DA).
    rgb_data = []
    for v in field.getdata():
        t = v / 255.0
        r = int(198 + t * (237 - 198))
        g = int(188 + t * (231 - 188))
        b = int(170 + t * (218 - 170))
        rgb_data.append((r, g, b))

    out = Image.new("RGB", (size, size))
    out.putdata(rgb_data)
    out.save(out_path, format="PNG", optimize=True)
    print(f"Saved seamless fog base {out_path} ({size}x{size})")


def generate_fog_wisps(out_path: Path, size: int = 384) -> None:
    puffs = _paint_wrapped_puffs(size, count=22, r_min=22, r_max=64, blur_radius=14.0, seed=505)
    detail = _periodic_noise_layer(size, grid=12, seed=606)
    alpha_field = ImageChops.multiply(puffs, detail)

    # Soften peak opacity (~0..135) for wispy cream cloud tufts layered at a non-harmonic scale.
    alpha_lut = alpha_field.point(lambda v: max(0, min(135, int((v / 255.0) ** 1.15 * 195))))
    out = Image.new("RGBA", (size, size), (248, 243, 232, 0))
    out.putalpha(alpha_lut)
    out.save(out_path, format="PNG", optimize=True)
    print(f"Saved seamless fog wisps {out_path} ({size}x{size})")


if __name__ == "__main__":
    drawable_dir = Path("android/app/src/main/res/drawable-nodpi")
    drawable_dir.mkdir(parents=True, exist_ok=True)
    generate_fog_canvas(drawable_dir / "fog_canvas.png")
    generate_fog_wisps(drawable_dir / "fog_wisps.png")
