#!/usr/bin/env python3
"""Draws the picture GitHub shows for a link to the repository,
docs/social-preview.png, 1280 by 640: the icon, the name and a line on the
left, and the graph turned on its side running off the right edge. Needs Pillow.

    python3 scripts/social.py
"""
import os

from PIL import Image, ImageDraw, ImageFilter, ImageFont

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
W, H = 1280, 640
# Catppuccin Mocha, as the icon.
BASE, CRUST, TEXT, SUBTEXT, MAUVE = (30, 30, 46), (17, 17, 27), (205, 214, 244), (166, 173, 200), (203, 166, 247)
SAPPHIRE = (116, 199, 236)  # the color of what AI does, in the app
FONT = "/System/Library/Fonts/HelveticaNeue.ttc"


def font(size, bold=False):
    return ImageFont.truetype(FONT, size, index=1 if bold else 0)


def rounded(im, radius):
    mask = Image.new("L", im.size, 0)
    ImageDraw.Draw(mask).rounded_rectangle((0, 0, im.size[0] - 1, im.size[1] - 1), radius, fill=255)
    im.putalpha(mask)
    return im


def main():
    # The ground: from the base at the top to the crust at the foot.
    sheet = Image.new("RGB", (W, H))
    d = ImageDraw.Draw(sheet)
    for y in range(H):
        t = y / (H - 1)
        d.line([(0, y), (W, y)], fill=tuple(round(a + (b - a) * t) for a, b in zip(BASE, CRUST)))

    # The graph turned on its side: the left of the picture of the README,
    # larger than the card, so that it runs off its right edge and its foot.
    shot = Image.open(os.path.join(ROOT, "docs/images/across-dark.png")).convert("RGB")
    shot = shot.crop((0, 0, 1700, 1120)).resize((850, 560), Image.LANCZOS)
    shot = rounded(shot.convert("RGBA"), 18)
    at = (560, 96)
    shadow = Image.new("RGBA", (W, H), (0, 0, 0, 0))
    ImageDraw.Draw(shadow).rounded_rectangle((at[0], at[1] + 14, at[0] + shot.size[0], at[1] + shot.size[1]), 18, fill=(0, 0, 0, 170))
    sheet.paste(shadow.filter(ImageFilter.GaussianBlur(28)), (0, 0), shadow.filter(ImageFilter.GaussianBlur(28)))
    sheet.paste(shot, at, shot)
    ImageDraw.Draw(sheet).rounded_rectangle((at[0], at[1], at[0] + shot.size[0], at[1] + shot.size[1]), 18, outline=(69, 71, 90), width=2)

    # The icon, the name, and what it is.
    icon = Image.open(os.path.join(ROOT, "resources/icon.png")).convert("RGBA").resize((150, 150), Image.LANCZOS)
    sheet.paste(icon, (62, 112), icon)
    d = ImageDraw.Draw(sheet)
    d.text((80, 268), "Catree", font=font(92, bold=True), fill=TEXT)
    d.text((82, 380), "Your git history,", font=font(32), fill=SUBTEXT)
    d.text((82, 422), "side by side.", font=font(32), fill=SUBTEXT)
    # What AI does, its name on a label of the color AI has in the app.
    ai = font(30, bold=True)
    x, y, pad = 82, 494, 14
    w = d.textlength("AI", font=ai)
    # The label is as far above the letters as below them, by their ink and
    # not by the line of the font, which leaves room under them for letters
    # with tails; they stand on the line of the words after them.
    left, top, right, bottom = d.textbbox((0, 0), "AI", font=ai)
    d.rounded_rectangle((x, y + top - 12, x + w + 2 * pad, y + bottom + 12), 10, fill=SAPPHIRE)
    d.text((x + pad + w / 2 - (left + right) / 2, y), "AI", font=ai, fill=CRUST)
    d.text((x + w + 2 * pad + 14, y), "drafts. You decide.", font=ai, fill=TEXT)
    d.text((82, 568), "Open source  ·  macOS  ·  Windows  ·  Linux", font=font(21), fill=MAUVE)

    sheet.save(os.path.join(ROOT, "docs/social-preview.png"))


if __name__ == "__main__":
    main()
