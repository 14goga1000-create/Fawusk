"""Generates installer artwork (header.bmp, welcome.bmp, fawusk.ico) for the NSIS installer.

Run from the repository root:  python installer/windows/make_assets.py
Requires Pillow. The generated files are committed so end-user builds do not need Python/Pillow.
"""
from PIL import Image, ImageDraw, ImageFont
import os

ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), '..', '..'))
OUT = os.path.dirname(os.path.abspath(__file__))
FONTS = r'C:\Windows\Fonts'


def font(candidates, size):
    for c in candidates:
        p = os.path.join(FONTS, c)
        if os.path.exists(p):
            return ImageFont.truetype(p, size)
        if os.path.isabs(c) and os.path.exists(c):
            return ImageFont.truetype(c, size)
    return ImageFont.load_default()


def bold(size):
    return font(['segoeuib.ttf', '/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf'], size)


def black(size):
    return font(['seguibl.ttf', 'segoeuib.ttf', '/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf'], size)


def reg(size):
    return font(['segoeui.ttf', '/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf'], size)


def draw_logo(im, x, y, size, blue=(39, 131, 222), white=(255, 255, 255), dot=(187, 216, 245)):
    d = ImageDraw.Draw(im)
    r = size // 4
    d.rounded_rectangle([x, y, x + size, y + size], radius=r, fill=blue)
    u = size / 42.0
    def bar(x0, y0, x1, y1, fill):
        d.rounded_rectangle([x + x0 * u, y + y0 * u, x + x1 * u, y + y1 * u], radius=max(1, int(1.4 * u)), fill=fill)
    bar(9, 8, 15, 34, white)
    bar(9, 8, 32, 15, white)
    bar(9, 19, 26, 26, white)
    bar(28, 27, 34, 34, dot)


def make_ico():
    src = Image.open(os.path.join(ROOT, 'winres', 'icon.png')).convert('RGBA')
    src.save(os.path.join(OUT, 'fawusk.ico'), format='ICO', sizes=[(16, 16), (24, 24), (32, 32), (48, 48), (64, 64), (128, 128), (256, 256)])


def make_header():
    W, H = 150, 57
    im = Image.new('RGB', (W, H), (255, 255, 255))
    d = ImageDraw.Draw(im)
    draw_logo(im, 6, 11, 36)
    d.text((50, 9), 'Fawusk', font=bold(19), fill=(32, 44, 57))
    d.text((51, 33), 'beta 7.1', font=reg(11), fill=(106, 118, 131))
    im.save(os.path.join(OUT, 'header.bmp'), format='BMP')


def make_welcome():
    W, H = 164, 314
    top, bot = (44, 142, 236), (20, 76, 142)
    im = Image.new('RGB', (W, H))
    px = im.load()
    for y in range(H):
        t = y / (H - 1)
        c = tuple(int(top[i] + (bot[i] - top[i]) * t) for i in range(3))
        for x in range(W):
            px[x, y] = c
    d = ImageDraw.Draw(im, 'RGBA')
    # soft decorative circles
    d.ellipse([-62, -54, 94, 102], fill=(255, 255, 255, 16))
    d.ellipse([92, 232, 232, 372], fill=(255, 255, 255, 14))
    d.ellipse([68, 90, 152, 174], outline=(255, 255, 255, 28), width=2)
    d.ellipse([18, 168, 54, 204], outline=(255, 255, 255, 20), width=1)
    # logo tile
    tile = 78
    x0, y0 = (W - tile) // 2, 42
    d.rounded_rectangle([x0 - 6, y0 - 6, x0 + tile + 6, y0 + tile + 6], radius=26, fill=(255, 255, 255, 38))
    draw_logo(im, x0, y0, tile, blue=(255, 255, 255), white=(29, 111, 196), dot=(29, 111, 196))
    def center(text, fnt, y, fill):
        b = d.textbbox((0, 0), text, font=fnt)
        d.text(((W - (b[2] - b[0])) / 2 - b[0], y), text, font=fnt, fill=fill)
    center('Fawusk', black(32), 144, (255, 255, 255))
    # version pill
    label = 'beta 7.1'
    b = d.textbbox((0, 0), label, font=bold(14))
    tw = b[2] - b[0]
    d.rounded_rectangle([(W - tw) / 2 - 12, 184, (W + tw) / 2 + 12, 210], radius=13, fill=(255, 255, 255, 36))
    center(label, bold(14), 189, (232, 242, 254))
    d.line([34, 226, W - 34, 226], fill=(255, 255, 255, 64), width=1)
    center('Архиватор', reg(13), 236, (232, 242, 254))
    center('Windows · Linux', reg(12), 254, (207, 227, 250))
    center('FAW · ZIP · RAR · 7z · ISO', reg(10), 290, (190, 216, 245))
    im.save(os.path.join(OUT, 'welcome.bmp'), format='BMP')


if __name__ == '__main__':
    make_ico()
    make_header()
    make_welcome()
    print('installer assets written to', OUT)
