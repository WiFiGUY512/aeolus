#!/usr/bin/env python3
"""Draws the app's icon.png and logo.png from the Aeolus mark (0458).

The mark is internal/ui/static/mark-head.svg: its numbers are below, so
this needs Pillow and no SVG reader. Run by hand when the mark changes:

    python3 deploy/homeassistant/icon.py

Home Assistant shows icon.png (128 x 128) in its lists and logo.png
(250 x 100) on the app's page. Both are the mark, light, on the dark of
the manager's own header, so they read on a light page and a dark one.
It draws the integration's brand/icon.png (256) and icon@2x.png (512) too.
"""
import math
import os

from PIL import Image, ImageDraw

HEAD = (0x16, 0x19, 0x1D, 255)  # --head
INK = (0xF0, 0xF5, 0xF6, 255)  # the mark's stroke of the letter
ARC = (0x60, 0xC4, 0xD9, 255)  # its two arcs
CENTER = (7.6, 44.0)  # every arc of the mark is about this point
LIFT = -1.72  # the mark's own translate
OVER = 8  # drawn this many times larger, then made smaller


def arc(radius, start, end, steps=64):
    """Points along the arc about CENTER, angles in degrees, y down."""
    return [
        (
            CENTER[0] + radius * math.cos(math.radians(start + (end - start) * i / steps)),
            CENTER[1] + radius * math.sin(math.radians(start + (end - start) * i / steps)),
        )
        for i in range(steps + 1)
    ]


def angle(x, y):
    return math.degrees(math.atan2(y - CENTER[1], x - CENTER[0]))


def band(radius, start, width=5.6):
    """A stroke of the mark: an arc from its start angle to the baseline."""
    return arc(radius + width / 2, start, 0) + arc(radius - width / 2, 0, start)


def shapes():
    leg = [(1, 44), (17.23, 6.31)] + arc(38.9, angle(17.23, 6.31), angle(20.9, 7.44), 8) + [(7.6, 44)]
    bar = [(10.09, 26.15), (25.18, 26.15), (25.18, 31.15), (10.09, 31.15)]
    return [
        (leg, INK),
        (bar, INK),
        (band(23.34, angle(15.58, 22.07)), ARC),
        (band(36.1, angle(19.95, 10.08)), ARC),
    ]


def draw(width, height, mark, path):
    """One picture: a rounded dark tile, the 48-unit mark `mark` pixels high."""
    w, h = width * OVER, height * OVER
    picture = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    pen = ImageDraw.Draw(picture)
    pen.rounded_rectangle([0, 0, w - 1, h - 1], radius=min(w, h) * 0.19, fill=HEAD)
    scale = mark * OVER / 48
    # The mark's ink is 1 to 46.5 across and 2.9 to 42.3 down its 48 units.
    left = (w - (1 + 46.5) * scale) / 2
    top = (h - (2.9 + 42.3) * scale) / 2
    for points, colour in shapes():
        pen.polygon([(left + x * scale, top + (y + LIFT) * scale) for x, y in points], fill=colour)
    picture.resize((width, height), Image.LANCZOS).save(path, optimize=True)


if __name__ == "__main__":
    here = os.path.join(os.path.dirname(os.path.abspath(__file__)), "aeolus")
    draw(128, 128, 92, os.path.join(here, "icon.png"))
    draw(250, 100, 76, os.path.join(here, "logo.png"))
    # The integration's own (0460): Home Assistant shows a custom
    # integration's brand/ pictures, at these sizes.
    brand = os.path.join(os.path.dirname(here), "custom_components", "aeolus_wifi_manager", "brand")
    os.makedirs(brand, exist_ok=True)
    draw(256, 256, 184, os.path.join(brand, "icon.png"))
    draw(512, 512, 368, os.path.join(brand, "icon@2x.png"))
