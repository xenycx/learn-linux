#!/usr/bin/env python3
"""Build web/fonts/georgian-mono.woff2: Noto Sans Georgian made monospace.

The terminal and code editor use JetBrains Mono, which has no Georgian, so the
browser fell back to a proportional font and the letters did not fit the
terminal cells. This takes the variable Noto Sans Georgian (OFL), picks a
narrow width, then fits every glyph into JetBrains Mono's cell (0.6 em),
centred. Run it again only if the source font changes:

    python3 tools/georgian-mono.py
"""
from pathlib import Path

from fontTools.pens.recordingPen import DecomposingRecordingPen
from fontTools.pens.transformPen import TransformPen
from fontTools.pens.ttGlyphPen import TTGlyphPen
from fontTools.subset import Options, Subsetter
from fontTools.ttLib import TTFont
from fontTools.varLib.instancer import instantiateVariableFont

ROOT = Path(__file__).resolve().parent.parent
SRC = ROOT / 'node_modules/@fontsource-variable/noto-sans-georgian/files/noto-sans-georgian-georgian-wdth-normal.woff2'
OUT = ROOT / 'web/fonts/georgian-mono.woff2'
NAME = 'Lab Mono Georgian'
CELL = 0.6    # JetBrains Mono advance, in em
PAD = 0.035   # side room each side, in em, so letters do not touch
WDTH = 75     # narrower letters need less squeezing

font = TTFont(SRC)
font = instantiateVariableFont(font, {'wght': 400, 'wdth': WDTH})
upm = font['head'].unitsPerEm
adv = round(CELL * upm)
room = adv - 2 * round(PAD * upm)
glyf, hmtx, gs = font['glyf'], font['hmtx'], font.getGlyphSet()

for name in font.getGlyphOrder():
	g = glyf[name]
	if g.numberOfContours == 0:  # empty (space)
		hmtx[name] = (adv, 0)
		continue
	rec = DecomposingRecordingPen(gs)
	gs[name].draw(rec)
	g.recalcBounds(glyf)
	ink = g.xMax - g.xMin
	sx = min(1.0, room / ink) if ink else 1.0
	dx = (adv - ink * sx) / 2 - g.xMin * sx
	pen = TTGlyphPen(None)
	rec.replay(TransformPen(pen, (sx, 0, 0, 1, dx, 0)))
	glyf[name] = pen.glyph()
	glyf[name].recalcBounds(glyf)
	hmtx[name] = (adv, glyf[name].xMin)

font['post'].isFixedPitch = 1
font['OS/2'].xAvgCharWidth = adv
font['hhea'].advanceWidthMax = adv
for rec in font['name'].names:
	if rec.nameID in (1, 4, 16):
		rec.string = NAME
	elif rec.nameID == 6:
		rec.string = NAME.replace(' ', '') + '-Regular'
	elif rec.nameID == 3:
		rec.string = NAME + ' Regular'

opts = Options()
opts.flavor = 'woff2'
opts.layout_features = ['*']
opts.name_IDs = ['*']
opts.drop_tables += ['STAT']
sub = Subsetter(opts)
sub.populate(unicodes=[*range(0x10A0, 0x1100), *range(0x1C90, 0x1CC0), *range(0x2D00, 0x2D30)])
sub.subset(font)
font.flavor = 'woff2'
OUT.parent.mkdir(parents=True, exist_ok=True)
font.save(OUT)
print(OUT, OUT.stat().st_size, 'bytes')
