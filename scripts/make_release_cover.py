from __future__ import annotations

import argparse
from pathlib import Path
import numpy as np
from PIL import Image, ImageDraw, ImageFilter, ImageFont

W, H = 1600, 900
FONT_DIR = Path(r"C:\Windows\Fonts")
COVER_URL = "github.com/14goga1000-create/Fawusk"

RELEASES = {
    "beta11": {
        "pill": "Beta 1.1",
        "engine": "Engine 2.0.1",
        "subtitle": "Fawusk Beta 1.1 · Engine 2.0.1",
        "tagline": "bugfix release · FAW 4 v1 · CustomAV v6",
        "footer": "FAW 4 V1 · ENGINE 2.0.1 · CUSTOMAV V6",
        "label": "RELEASE NOTES · ENGINE 2.0.1",
        "title": "Fawusk Beta 1.1 - bugfix release",
        "items": [
            "Deep bug hunt across engine, CLI, FAW 4, CustomAV and UI",
            "Engine 2.0.1: archive, codec and security fixes",
            "FAW 4: safer repair, better limits and path checks",
            "CustomAV v6: fewer false positives, cleaner verdicts",
            "UI: Windows GUI, Linux web UI and CLI polish",
            "Full QA: vet, tests, fuzz, FP/EICAR, Linux build",
        ],
    },
    "beta2": {
        "pill": "Beta 2",
        "engine": "Engine 2.1.0",
        "subtitle": "Fawusk Beta 2 · Engine 2.1.0",
        "tagline": "core APIs · batch verification · workflow UI",
        "footer": "FAW 4 · ENGINE 2.1.0 · CUSTOMAV V6",
        "label": "RELEASE NOTES · ENGINE 2.1.0",
        "title": "Fawusk Beta 2 - core and workflow",
        "items": [
            "Core APIs: CodecCapabilities and archive planning",
            "Batch Verify, Inspect and Scan with cancellation",
            "FAW 4 read-only Inspect, Verify and PreviewRepair",
            "Hardening: short-write, recovery metadata, volume checks",
            "Faster large-catalog decode with lower memory use",
            "Web UI progress, stall detection and private history",
        ],
    },
    "beta3": {
        "pill": "Beta 3",
        "engine": "Engine 3.0.0",
        "subtitle": "Fawusk Beta 3 · Engine 3.0.0",
        "tagline": "FAW 5 · content chunks · dedup · AES-256-GCM",
        "footer": "FAW 5 · ENGINE 3.0.0 · CUSTOMAV V6",
        "label": "RELEASE NOTES · ENGINE 3.0.0",
        "title": "Fawusk Beta 3 - FAW 5 and Engine 3.0",
        "items": [
            "FAW 5: content-defined chunks with FastCDC",
            "In-archive SHA-256 deduplication and real savings",
            "Per-chunk FE1, Zstd, Store or automatic compression",
            "AES-256-GCM encryption with PBKDF2-HMAC-SHA256",
            "Pack, list, verify and unpack FAW 5 in CLI and GUI",
            "FAW 4 stays compatible; CustomAV scans FAW 5 too",
        ],
    },
    "beta4": {
        "pill": "Beta 4",
        "engine": "Engine 3.1.0",
        "subtitle": "Fawusk Beta 4 · Engine 3.1.0",
        "tagline": "FAW 5 update · convert · limits · archive manager",
        "footer": "FAW 5 · ENGINE 3.1.0 · CUSTOMAV V7",
        "label": "RELEASE NOTES · ENGINE 3.1.0",
        "title": "Fawusk Beta 4 - update, convert and limits",
        "items": [
            "FAW 5 update: add, replace, rename and delete entries",
            "Reuses existing chunks; encrypted dedup keyed with HMAC",
            "Convert between ZIP, FAWARC and FAW 5 with limits",
            "CustomAV v7: rule IDs, bounded evidence and snippets",
            "Archive manager: titles, passwords, three-dot menu",
            "Stability: server busy guard, deadlines, modal deadlock fix",
        ],
    },
    "beta5": {
        "pill": "Beta 5",
        "engine": "Engine 4.0.0",
        "subtitle": "Fawusk Beta 5 · Engine 4.0.0",
        "tagline": "FAW 5 recovery · multi-volume · browser editor",
        "footer": "FAW 5 · ENGINE 4.0.0 · CUSTOMAV V7",
        "label": "RELEASE NOTES · ENGINE 4.0.0",
        "title": "Fawusk Beta 5 - recovery and volumes",
        "items": [
            "FAW 5 recovery: XOR parity and duplicate header/metadata",
            "Multi-volume .faw.001... sets read, update and convert",
            "Atomic repair for one damaged chunk per parity group",
            "Browser FAW 5 editor: add, replace, rename, delete",
            "Recovery, volumes, codecs and limits in CLI and GUI",
            "Engine 4.0.0: FAW 1-5, ZIP, 7z/RAR read, CustomAV v7",
        ],
    },
    "beta6": {
        "pill": "Beta 6",
        "engine": "Engine 4.1.0",
        "subtitle": "Fawusk Beta 6 · Engine 4.1.0",
        "tagline": "in-app updates · light console CLI · speed",
        "footer": "FAW 5 · ENGINE 4.1.0 · CUSTOMAV V7",
        "label": "RELEASE NOTES · ENGINE 4.1.0",
        "title": "Fawusk Beta 6 - updates, light CLI and speed",
        "items": [
            "In-app updates: downloads the installer, verifies SHA-256",
            "Installs silently, closes Fawusk and opens the new version",
            "Light console CLI: FAW 5 and ZIP only, fast mode only",
            "Separate CLI binary ~2.8 MB on Windows and Linux",
            "Engine 4.1.0: more public types and faster hot paths",
            "FAW 5 recovery, volumes, browser editor, update/convert",
        ],
    },
    "beta7": {
        "pill": "Beta 7",
        "engine": "Engine 4.2.0",
        "subtitle": "Fawusk Beta 7 · Engine 4.2.0",
        "tagline": "compact console CLI · faster engine · PE viewer",
        "footer": "FAW 5 · ENGINE 4.2.0 · CUSTOMAV V7",
        "label": "RELEASE NOTES · ENGINE 4.2.0",
        "title": "Fawusk Beta 7 - compact CLI and PE viewer",
        "items": [
            "Compact console CLI: smaller Windows and Linux binaries",
            "Less code: no fmt, crypto/rand or stdlib ZIP in the CLI",
            "Engine 4.2.0: faster FAW 5 streaming, verify and recovery",
            "Built-in EXE inspector: PE headers, imports, exports, strings",
            "Installer text and settings label backgrounds fixed",
            "FAW 5 and ZIP only: fast pack, list, verify and unpack",
        ],
    },
    "beta7_1": {
        "pill": "Beta 7.1",
        "engine": "Engine 4.2.1",
        "subtitle": "Fawusk Beta 7.1 · Engine 4.2.1",
        "tagline": "bugfixes · CLI safety · engine 4.2.1 · window focus",
        "footer": "FAW 5 · ENGINE 4.2.1 · CUSTOMAV V7",
        "label": "RELEASE NOTES · ENGINE 4.2.1",
        "title": "Fawusk Beta 7.1 - bugfix release",
        "items": [
            "CLI: no output inside inputs or case-only ZIP names",
            "CLI: bounded ZIP verify, exclusive destination folders",
            "CLI: safe publish with no overwrite race",
            "Engine 4.2.1: ZIP Unix mode and symlink fix",
            "Windows: update prompt above apps when minimized",
            "FAW 5 format unchanged; Beta 3-7 archives compatible",
        ],
    },
    "beta8": {
        "pill": "Beta 8",
        "engine": "Engine 4.3.0",
        "subtitle": "Fawusk Beta 8 · Engine 4.3.0",
        "tagline": "faster startup · What's new · PE as folder · fixes",
        "footer": "FAW 5 · ENGINE 4.3.0 · CUSTOMAV V7",
        "label": "RELEASE NOTES · ENGINE 4.3.0",
        "title": "Fawusk Beta 8 - faster startup and fixes",
        "items": [
            "Deferred table and hover init; lighter first window paint",
            "What's new dialog after an update in the app language",
            "PE viewer opens EXE structure as a browsable folder",
            "Fixed clipped update dialog buttons and maximized layout",
            "Engine 4.3.0: FAW 5 Pack/Update reuses one chunk buffer",
            "FAW 5 format unchanged; CLI stays fast and compact",
        ],
    },
    "beta8_1": {
        "pill": "Beta 8.1",
        "engine": "Engine 4.3.0",
        "subtitle": "Fawusk Beta 8.1 · Engine 4.3.0",
        "tagline": "update dialog fix · clean process name · Beta 8 retained",
        "footer": "FAW 5 · ENGINE 4.3.0 · CUSTOMAV V7",
        "label": "RELEASE NOTES · ENGINE 4.3.0",
        "title": "Fawusk Beta 8.1 - dialog and name fix",
        "items": [
            "Update dialog fits its client area; buttons always visible",
            "Update prompt also fits by client size at any DPI",
            "Versioned EXE: Task Manager shows the current name",
            "Retains What's new, PE folder view and update fixes",
            "Retains Engine 4.3.0 FAW 5 pack/update speedups",
            "FAW 5 format unchanged; compact FAW 5 + ZIP CLI",
        ],
    },
    "beta9": {
        "pill": "Beta 9",
        "engine": "Engine 4.4.0",
        "subtitle": "Fawusk Beta 9 · Engine 4.4.0",
        "tagline": "MegaPatch I · FAW 5 fixes · golden fixtures · RPM",
        "footer": "FAW 5 · ENGINE 4.4.0 · CUSTOMAV V7",
        "label": "RELEASE NOTES · ENGINE 4.4.0",
        "title": "Fawusk Beta 9 - MegaPatch I",
        "items": [
            "FAW 5: directories now round-trip cleanly on Linux",
            "RAR DOS/Unix timestamps normalized to UTC",
            "Pinned golden fixtures: plain and encrypted FAW 5",
            "CI: mandatory core, race and GUI smoke tests",
            "Repository cleaned: sources live in cmd/fawusk",
            "New RPM package for Red OS, Alt and Astra schools",
        ],
    },
    "beta10": {
        "pill": "Beta 10",
        "engine": "Engine 4.4.0",
        "subtitle": "Fawusk Beta 10 · Engine 4.4.0",
        "tagline": "final beta · Engine 4.4 frozen · FAW 5 v5",
        "footer": "FAW 5 v5 · ENGINE 4.4.0 · CUSTOMAV V7",
        "label": "RELEASE NOTES · BETA 10",
        "title": "Fawusk Beta 10 - final beta",
        "items": [
            "Final beta: bugfix stabilization only, no new features",
            "Engine frozen at 4.4.0; FAW 5 v5 format frozen",
            "RPM package for Red OS, Alt and Astra included",
            "Mandatory CI: core, race and Windows GUI smoke",
            "Repository clean: sources live in cmd/fawusk",
            "Next: RC final fixes, then stable v1.0 and wiki",
        ],
    },
}

CHIPS = [("Tests green", 122), ("FP clear", 95), ("EICAR 100", 125)]


def font(name: str, size: int) -> ImageFont.FreeTypeFont:
    path = FONT_DIR / name
    if not path.exists():
        path = FONT_DIR / "segoeui.ttf"
    return ImageFont.truetype(str(path), size)


def bilinear(size: tuple[int, int], corners: tuple[tuple[int, int, int], ...]) -> Image.Image:
    tl, tr, bl, br = corners
    w, h = size
    tx = np.linspace(0.0, 1.0, w, dtype=np.float32)[None, :, None]
    ty = np.linspace(0.0, 1.0, h, dtype=np.float32)[:, None, None]
    c = np.array([tl, tr, bl, br], dtype=np.float32)
    arr = (1 - tx) * (1 - ty) * c[0] + tx * (1 - ty) * c[1] + (1 - tx) * ty * c[2] + tx * ty * c[3]
    return Image.fromarray(np.clip(arr + 0.5, 0, 255).astype(np.uint8), "RGB")


def text_box(draw: ImageDraw.ImageDraw, text: str, f: ImageFont.FreeTypeFont) -> tuple[int, int, int, int]:
    return draw.textbbox((0, 0), text, font=f)


def draw_text_at(draw: ImageDraw.ImageDraw, text: str, f: ImageFont.FreeTypeFont, left: float, top: float, fill) -> None:
    l, t, r, b = text_box(draw, text, f)
    draw.text((left - l, top - t), text, font=f, fill=fill)


def draw_text_center(draw: ImageDraw.ImageDraw, text: str, f: ImageFont.FreeTypeFont, cx: float, cy: float, fill) -> None:
    l, t, r, b = text_box(draw, text, f)
    draw.text((cx - (r + l) / 2, cy - (b + t) / 2), text, font=f, fill=fill)


def fit_font(draw: ImageDraw.ImageDraw, text: str, name: str, start: int, max_width: float, min_size: int = 24) -> ImageFont.FreeTypeFont:
    for size in range(start, min_size - 1, -1):
        f = font(name, size)
        l, t, r, b = text_box(draw, text, f)
        if r - l <= max_width:
            return f
    return font(name, min_size)


def make_cover(key: str) -> Image.Image:
    meta = RELEASES[key]
    img = Image.new("RGB", (W, H), (245, 248, 253))
    img = bilinear((W, H), ((247, 249, 253), (238, 244, 252), (241, 245, 252), (234, 241, 251)))

    # subtle shadows under the left panel and right card
    shadow = Image.new("RGBA", (W, H), (0, 0, 0, 0))
    sd = ImageDraw.Draw(shadow)
    sd.rounded_rectangle((60, 62, 636, 850), radius=36, fill=(19, 46, 99, 34))
    sd.rounded_rectangle((695, 66, 1546, 848), radius=34, fill=(24, 55, 105, 26))
    shadow = shadow.filter(ImageFilter.GaussianBlur(14))
    img = Image.alpha_composite(img.convert("RGBA"), shadow).convert("RGB")

    # left panel with diagonal bilinear gradient
    panel_size = (576, 788)
    panel = bilinear(panel_size, ((13, 32, 74), (36, 77, 157), (18, 52, 143), (37, 99, 234)))
    mask = Image.new("L", panel_size, 0)
    ImageDraw.Draw(mask).rounded_rectangle((0, 0, panel_size[0] - 1, panel_size[1] - 1), radius=42, fill=255)
    img.paste(panel, (56, 56), mask)

    d = ImageDraw.Draw(img)

    # right card
    d.rounded_rectangle((691, 59, 1541, 841), radius=30, fill=(255, 255, 255))

    # logo: white rounded square + blue gradient inner square + white F.
    d.rounded_rectangle((100, 100, 222, 222), radius=25, fill=(255, 255, 255))
    inner_size = 88
    inner = bilinear((inner_size, inner_size), ((74, 166, 249), (66, 156, 245), (48, 134, 236), (42, 124, 230)))
    imask = Image.new("L", (inner_size, inner_size), 0)
    ImageDraw.Draw(imask).rounded_rectangle((0, 0, inner_size - 1, inner_size - 1), radius=17, fill=255)
    img.paste(inner, (117, 117), imask)
    d = ImageDraw.Draw(img)
    f_logo = fit_font(d, "F.", "segoeuib.ttf", 74, 56, 50)
    draw_text_center(d, "F.", f_logo, 160, 159, (255, 255, 255))

    # left panel typography
    fawusk_font = font("seguisb.ttf", 105)
    draw_text_at(d, "Fawusk", fawusk_font, 107, 285, (255, 255, 255))

    d.rounded_rectangle((100, 414, 250, 465), radius=26, fill=(255, 255, 255))
    pill_font = font("seguisb.ttf", 24)
    draw_text_center(d, meta["pill"], pill_font, 175, 440, (16, 68, 214))

    sub_font = font("seguisb.ttf", 26)
    draw_text_at(d, meta["subtitle"], sub_font, 102, 517, (255, 255, 255))
    tag_font = font("seguisb.ttf", 20)
    draw_text_at(d, meta["tagline"], tag_font, 102, 561, (203, 224, 255))
    foot_font = font("consolab.ttf", 17)
    draw_text_at(d, meta["footer"], foot_font, 102, 762, (205, 222, 251))

    # left divider (semi-transparent white)
    ov = Image.new("RGBA", img.size, (0, 0, 0, 0))
    od = ImageDraw.Draw(ov)
    od.line((100, 725, 587, 725), fill=(255, 255, 255, 128), width=1)
    od.line((100, 726, 587, 726), fill=(255, 255, 255, 255), width=1)
    od.line((100, 727, 587, 727), fill=(255, 255, 255, 128), width=1)
    img = Image.alpha_composite(img.convert("RGBA"), ov).convert("RGB")
    d = ImageDraw.Draw(img)

    # right card typography
    label_font = font("consolab.ttf", 20)
    draw_text_at(d, meta["label"], label_font, 753, 132, (31, 95, 234))

    title_font = fit_font(d, meta["title"], "segoeuib.ttf", 43, 700, 34)
    draw_text_at(d, meta["title"], title_font, 756, 184, (15, 36, 81))

    item_font = font("seguisb.ttf", 25)
    num_font = font("segoeuib.ttf", 20)
    for i, item in enumerate(meta["items"]):
        y = 269 + i * 66
        d.rounded_rectangle((751, y, 782, y + 31), radius=8, fill=(238, 244, 255))
        draw_text_center(d, str(i + 1), num_font, 766.5, y + 15.5, (31, 95, 234))
        l, t, r, b = text_box(d, item, item_font)
        if r - l > 690:
            raise ValueError(f"{key} item {i + 1} too wide: {r - l}px")
        draw_text_at(d, item, item_font, 802, y + 7, (30, 53, 95))

    d.line((744, 706, 1490, 706), fill=(228, 238, 249), width=1)
    url_font = font("seguisb.ttf", 18)
    draw_text_at(d, COVER_URL, url_font, 753, 734, (84, 107, 151))

    x = 750
    chip_font = font("seguisb.ttf", 17)
    for label, width in CHIPS:
        d.rounded_rectangle((x, 766, x + width - 1, 806), radius=20, fill=(241, 246, 253))
        draw_text_center(d, label, chip_font, x + (width - 1) / 2, 785.8, (12, 52, 107))
        x += width + 5

    return img


def main() -> None:
    ap = argparse.ArgumentParser(description="Generate Fawusk release covers using the Beta 1.1 template.")
    ap.add_argument("--out-dir", default=str(Path(__file__).resolve().parent.parent / "docs" / "covers"))
    ap.add_argument("--only", default="beta2,beta3,beta4,beta5,beta6,beta7,beta7_1,beta8,beta8_1,beta9,beta10", help="comma-separated releases: beta11,beta2,beta3,beta4,beta5,beta6,beta7,beta7_1,beta8,beta8_1,beta9,beta10")
    args = ap.parse_args()
    out_dir = Path(args.out_dir)
    out_dir.mkdir(parents=True, exist_ok=True)
    names = {"beta11": "RELEASE_COVER_BETA11.png", "beta2": "RELEASE_COVER_BETA2.png", "beta3": "RELEASE_COVER_BETA3.png", "beta4": "RELEASE_COVER_BETA4.png", "beta5": "RELEASE_COVER_BETA5.png", "beta6": "RELEASE_COVER_BETA6.png", "beta7": "RELEASE_COVER_BETA7.png", "beta7_1": "RELEASE_COVER_BETA7_1.png", "beta8": "RELEASE_COVER_BETA8.png", "beta8_1": "RELEASE_COVER_BETA8_1.png", "beta9": "RELEASE_COVER_BETA9.png", "beta10": "RELEASE_COVER_BETA10.png"}
    for key in [k.strip() for k in args.only.split(",") if k.strip()]:
        if key not in RELEASES:
            raise SystemExit(f"unknown release: {key}")
        out = out_dir / names[key]
        img = make_cover(key)
        img.save(out, "PNG", optimize=True)
        print(f"saved {out} {img.size} {out.stat().st_size} bytes")


if __name__ == "__main__":
    main()
