"""Draws the icon of the app: its paw print, upright, in the accent color of the dark theme on that
theme's ground. The same paw as the first screen shows.

    python3 scripts/icon/make.py          # writes scripts/icon/icon.svg
    make icon                             # that, then resources/icon.png from it (needs rsvg-convert)

The canvas is 1024 square. The ground is the rounded square macOS gives its icons, 824 across with the
margin around it that the system expects: an icon drawn to the edges looks too large in the Dock.
"""
import os

# The paw print, in a square of 100 with its toes up: as internal/app/paw.go draws it.
# The pad: from its top, round the right lobe, along the bottom, round the left lobe and back; each row is
# a cubic curve, two handles then where it ends.
PAD = [(62, 44, 68, 56, 74, 64), (80, 71, 88, 74, 88, 82), (88, 90, 80, 94, 72, 92), (64, 90, 58, 86, 50, 86),
       (42, 86, 36, 90, 28, 92), (20, 94, 12, 90, 12, 82), (12, 74, 20, 71, 26, 64), (32, 56, 38, 44, 50, 44)]
# The toes, left to right: where each is, its radii and its tilt.
TOES = [(13, 47, 11, 14, -22), (34, 21, 12, 16, -8), (66, 21, 12, 16, 8), (87, 47, 11, 14, 22)]

# Catppuccin Mocha, the dark theme the app comes with.
BASE, CRUST = "#1e1e2e", "#11111b"   # the ground, from its top to its foot
MAUVE = "#cba6f7"                    # the accent: the paw

SIZE = 600           # how wide the paw's square is, of the 1024
CENTER = (512, 520)  # where its middle is: a little low, the toes being lighter than the pad


def icon():
    parts = []
    for u, v, a, b, tilt in TOES:
        parts.append('<ellipse cx="%g" cy="%g" rx="%g" ry="%g" transform="rotate(%g %g %g)"/>' % (u, v, a, b, tilt, u, v))
    parts.append('<path d="M50 44 %s Z"/>' % " ".join("C%g %g %g %g %g %g" % c for c in PAD))
    return "\n".join([
        '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1024 1024">',
        '<defs><linearGradient id="ground" x1="0" y1="0" x2="0" y2="1">'
        '<stop offset="0" stop-color="%s"/><stop offset="1" stop-color="%s"/></linearGradient></defs>' % (BASE, CRUST),
        '<rect x="100" y="100" width="824" height="824" rx="186" fill="url(#ground)"/>',
        '<g transform="translate(%g %g) scale(%g) translate(-50 -50)" fill="%s">' % (CENTER[0], CENTER[1], SIZE / 100, MAUVE),
        "\n".join(parts),
        '</g>',
        # A faint light edge, which tells the icon from a dark Dock.
        '<rect x="101" y="101" width="822" height="822" rx="185" fill="none" stroke="#ffffff" stroke-opacity="0.09" stroke-width="2"/>',
        '</svg>',
        "",
    ])


if __name__ == "__main__":
    out = os.path.join(os.path.dirname(os.path.abspath(__file__)), "icon.svg")
    with open(out, "w") as f:
        f.write(icon())
    print(out)
