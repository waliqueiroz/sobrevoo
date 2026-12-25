package domain

import (
	"math"
	"strconv"
)

// The fixed look of the photo pins and card (020-track-photos), validated
// by the prototypes: a white pin with a dark camera pictogram standing on
// the trail, amber while its card is up, and a white-bordered card
// anchored at the bottom. No line joins pin to card — the user rejected
// it; the highlight and the card at the same time are the link.
var (
	PhotoPinFillColor      = RGB{0xFF, 0xFF, 0xFF}
	PhotoPinGlyphColor     = RGB{0x2B, 0x2B, 0x2B}
	PhotoPinHighlightColor = RGB{0xFF, 0xB0, 0x00}
	PhotoCardBorderColor   = RGB{0xFF, 0xFF, 0xFF}
)

const (
	// PhotoPinRadiusRatio sizes the pin's circle as a fraction of the
	// frame's height — 18 px at 960, the prototype's 36 px icon — with a
	// floor so it never disappears on a small resolution. The size is
	// constant on screen, whatever the camera distance.
	PhotoPinRadiusRatio = 18.0 / 960.0
	PhotoPinMinRadius   = 9.0

	// PhotoCardWidthRatio is the card's share of the frame's width, and
	// PhotoCardMaxHeightRatio the ceiling of its height as a share of the
	// frame's height; PhotoCardBottomRatio is its margin from the bottom.
	PhotoCardWidthRatio     = 0.72
	PhotoCardMaxHeightRatio = 0.42
	PhotoCardBottomRatio    = 36.0 / 960.0
)

// drawPhotoPins draws every pin of set on the terrain: the tip on the
// point of the ground, the circle above it. A pin behind the camera, off
// the frame or hidden by nearer terrain is not drawn — the depth test is
// the same one the trail and the marker use, decided at the tip, so a pin
// is never cut in half by the ground under it. The pin holding the
// highlighted photo (the one whose card is up; -1 for none) is bigger and
// amber-ringed.
func (s *Scene) drawPhotoPins(over overlay, ground terrain, plane framePlane, set PhotoSet, highlighted int) {
	height := float64(over.image.Resolution.Height)
	baseRadius := math.Max(PhotoPinMinRadius, PhotoPinRadiusRatio*height)

	for _, pin := range set.Pins {
		point := s.onGround(ground, plane, pin.Latitude, pin.Longitude)
		px, py, distance, ok := over.camera.project(point[0], point[1], point[2])
		if !ok {
			continue
		}
		width, frameHeight := over.image.Resolution.Width, over.image.Resolution.Height
		if px < -2*baseRadius || px > float64(width)+2*baseRadius || py < -3*baseRadius || py > float64(frameHeight)+baseRadius {
			continue
		}
		tipX := min(max(int(math.Floor(px)), 0), width-1)
		tipY := min(max(int(math.Floor(py)), 0), frameHeight-1)
		if !over.visible(tipX, tipY, distance) {
			continue
		}

		highlight := false
		for _, index := range pin.PhotoIndexes {
			if index == highlighted {
				highlight = true
			}
		}
		radius := baseRadius
		if highlight {
			radius *= 1.3
		}
		centerY := py - radius*1.45

		// The tip: a triangle from the circle down to the point.
		drawTriangle(over, px, py, px-radius*0.55, centerY+radius*0.55, px+radius*0.55, centerY+radius*0.55, PhotoPinFillColor)
		// Shadow, then the circle.
		drawDisc(over, px, centerY+radius*0.12, radius, RGB{0x10, 0x10, 0x10}, 0.35)
		drawDisc(over, px, centerY, radius, PhotoPinFillColor, 1)
		if highlight {
			drawRing(over, px, centerY, radius, math.Max(2, radius*0.18), PhotoPinHighlightColor)
		}
		drawCameraGlyph(over, px, centerY, radius)
		if len(pin.PhotoIndexes) > 1 {
			s.drawPinCount(over, px+radius*0.78, centerY-radius*0.78, radius*0.52, len(pin.PhotoIndexes))
		}
	}
}

// drawPinCount is the badge of a grouped pin: an amber disc with the count.
func (s *Scene) drawPinCount(over overlay, cx, cy, radius float64, count int) {
	drawDisc(over, cx, cy, radius, PhotoPinHighlightColor, 1)
	text := strconv.Itoa(count)
	ppem := max(8, int(radius*1.25))
	face := screenOverlay{image: over.image, face: s.face}
	width := 0
	for _, r := range text {
		mask, ok := s.face.glyph(r, ppem)
		width += glyphAdvance(mask, ok)
	}
	face.drawText(text, int(cx)-width/2, int(cy)-ppem/2, ppem, PhotoPinGlyphColor)
}

// drawCameraGlyph is the camera pictogram inside the pin: a rounded body,
// a bump on top and the lens.
func drawCameraGlyph(over overlay, cx, cy, radius float64) {
	bodyW, bodyH := radius*1.15, radius*0.82
	drawRoundedRect(over, cx-bodyW/2, cy-bodyH/2+radius*0.08, bodyW, bodyH, radius*0.18, PhotoPinGlyphColor, 1)
	drawRoundedRect(over, cx-radius*0.28, cy-bodyH/2-radius*0.14, radius*0.56, radius*0.3, radius*0.1, PhotoPinGlyphColor, 1)
	drawDisc(over, cx, cy+radius*0.08, radius*0.3, PhotoPinFillColor, 1)
	drawDisc(over, cx, cy+radius*0.08, radius*0.17, PhotoPinGlyphColor, 1)
}

// drawPhotoCard draws the card of photo over the finished frame: a dark
// gradient band at the bottom so the elevation profile recedes behind it,
// then the card — shadow, white border, rounded corners — with the photo
// inside. A vertical photo is cover-cropped near square, a horizontal one
// enters whole, as the prototypes did. Alpha is the fade; scale is the
// pause mode's entrance.
func (s *Scene) drawPhotoCard(image FrameImage, photo Photo, alpha, scale float64) {
	if alpha <= 0 {
		return
	}
	width, height := image.Resolution.Width, image.Resolution.Height

	// The band: darkens toward the bottom, with the card's own alpha.
	bandTop := int(float64(height) * 0.52)
	for y := bandTop; y < height; y++ {
		share := float64(y-bandTop) / float64(max(1, height-bandTop))
		coverage := alpha * 0.55 * share * share
		for x := 0; x < width; x++ {
			blendPixel(image, x, y, RGB{0x08, 0x08, 0x08}, coverage)
		}
	}

	cardW := PhotoCardWidthRatio * float64(width) * scale
	maxCardH := PhotoCardMaxHeightRatio * float64(height) * scale
	border := math.Max(3, float64(width)*0.014) * scale
	innerW := cardW - 2*border

	source := photo.Image
	if source.Width == 0 || source.Height == 0 {
		return
	}
	// Cover crop: the shown window of the photo has the card's aspect,
	// capped so a vertical photo shows near square instead of a tall card.
	aspect := float64(source.Width) / float64(source.Height)
	innerH := innerW / aspect
	if innerH > maxCardH-2*border {
		innerH = maxCardH - 2*border
	}
	cardH := innerH + 2*border
	cardX := (float64(width) - cardW) / 2
	cardY := float64(height) - PhotoCardBottomRatio*float64(height) - cardH
	corner := math.Max(6, float64(width)*0.03) * scale

	over := overlay{image: image}
	drawRoundedRect(over, cardX, cardY+border*0.9, cardW, cardH, corner, RGB{0x08, 0x08, 0x08}, alpha*0.45)
	drawRoundedRect(over, cardX, cardY, cardW, cardH, corner, PhotoCardBorderColor, alpha)

	// The photo, sampled from the cover window: centered horizontally,
	// focused a little above center vertically, where subjects usually are.
	shownAspect := innerW / innerH
	var cropX, cropY, cropW, cropH float64
	if aspect > shownAspect {
		cropH = float64(source.Height)
		cropW = cropH * shownAspect
		cropX = (float64(source.Width) - cropW) / 2
	} else {
		cropW = float64(source.Width)
		cropH = cropW / shownAspect
		cropY = (float64(source.Height) - cropH) * 0.38
	}

	x0, y0 := int(math.Ceil(cardX+border)), int(math.Ceil(cardY+border))
	x1, y1 := int(math.Floor(cardX+cardW-border)), int(math.Floor(cardY+cardH-border))
	for y := y0; y < y1; y++ {
		if y < 0 || y >= height {
			continue
		}
		v := (float64(y) - (cardY + border)) / innerH
		sourceY := cropY + v*cropH - 0.5
		for x := x0; x < x1; x++ {
			if x < 0 || x >= width {
				continue
			}
			if !insideRoundedRect(float64(x)+0.5, float64(y)+0.5, cardX+border, cardY+border, innerW, innerH, math.Max(2, corner-border)) {
				continue
			}
			u := (float64(x) - (cardX + border)) / innerW
			sourceX := cropX + u*cropW - 0.5
			blendPixel(image, x, y, sampleBilinear(source, sourceX, sourceY), alpha)
		}
	}
}

func drawDisc(over overlay, cx, cy, radius float64, color RGB, alpha float64) {
	x0 := max(int(math.Floor(cx-radius-1)), 0)
	x1 := min(int(math.Ceil(cx+radius+1)), over.image.Resolution.Width-1)
	y0 := max(int(math.Floor(cy-radius-1)), 0)
	y1 := min(int(math.Ceil(cy+radius+1)), over.image.Resolution.Height-1)
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			dx, dy := float64(x)+0.5-cx, float64(y)+0.5-cy
			coverage := math.Min(math.Max(radius+0.5-math.Sqrt(dx*dx+dy*dy), 0), 1)
			blendPixel(over.image, x, y, color, coverage*alpha)
		}
	}
}

func drawRing(over overlay, cx, cy, radius, thickness float64, color RGB) {
	x0 := max(int(math.Floor(cx-radius-1)), 0)
	x1 := min(int(math.Ceil(cx+radius+1)), over.image.Resolution.Width-1)
	y0 := max(int(math.Floor(cy-radius-1)), 0)
	y1 := min(int(math.Ceil(cy+radius+1)), over.image.Resolution.Height-1)
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			dx, dy := float64(x)+0.5-cx, float64(y)+0.5-cy
			from := math.Sqrt(dx*dx + dy*dy)
			coverage := math.Min(math.Max(radius+0.5-from, 0), 1) * math.Min(math.Max(from-(radius-thickness)+0.5, 0), 1)
			blendPixel(over.image, x, y, color, coverage)
		}
	}
}

func drawTriangle(over overlay, ax, ay, bx, by, cx, cy float64, color RGB) {
	x0 := max(int(math.Floor(math.Min(ax, math.Min(bx, cx))-1)), 0)
	x1 := min(int(math.Ceil(math.Max(ax, math.Max(bx, cx))+1)), over.image.Resolution.Width-1)
	y0 := max(int(math.Floor(math.Min(ay, math.Min(by, cy))-1)), 0)
	y1 := min(int(math.Ceil(math.Max(ay, math.Max(by, cy))+1)), over.image.Resolution.Height-1)
	edge := func(px, py, qx, qy, rx, ry float64) float64 {
		return (rx-px)*(qy-py) - (ry-py)*(qx-px)
	}
	area := edge(ax, ay, bx, by, cx, cy)
	if area == 0 {
		return
	}
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			px, py := float64(x)+0.5, float64(y)+0.5
			w0 := edge(bx, by, cx, cy, px, py) / area
			w1 := edge(cx, cy, ax, ay, px, py) / area
			w2 := edge(ax, ay, bx, by, px, py) / area
			if w0 >= 0 && w1 >= 0 && w2 >= 0 {
				blendPixel(over.image, x, y, color, 1)
			}
		}
	}
}

func insideRoundedRect(px, py, x, y, w, h, corner float64) bool {
	if px < x || px > x+w || py < y || py > y+h {
		return false
	}
	cx := math.Min(math.Max(px, x+corner), x+w-corner)
	cy := math.Min(math.Max(py, y+corner), y+h-corner)
	dx, dy := px-cx, py-cy
	return dx*dx+dy*dy <= corner*corner
}

func drawRoundedRect(over overlay, x, y, w, h, corner float64, color RGB, alpha float64) {
	x0 := max(int(math.Floor(x-1)), 0)
	x1 := min(int(math.Ceil(x+w+1)), over.image.Resolution.Width-1)
	y0 := max(int(math.Floor(y-1)), 0)
	y1 := min(int(math.Ceil(y+h+1)), over.image.Resolution.Height-1)
	for py := y0; py <= y1; py++ {
		for px := x0; px <= x1; px++ {
			fx, fy := float64(px)+0.5, float64(py)+0.5
			// Signed distance to the rounded rectangle, for a soft edge.
			cx := math.Min(math.Max(fx, x+corner), x+w-corner)
			cy := math.Min(math.Max(fy, y+corner), y+h-corner)
			outside := math.Hypot(fx-cx, fy-cy) - corner
			coverage := math.Min(math.Max(0.5-outside, 0), 1)
			blendPixel(over.image, px, py, color, coverage*alpha)
		}
	}
}

// sampleBilinear is the photo's color at a fractional position, bilinearly
// interpolated — the card is usually smaller than the photo, and nearest
// sampling would alias the detail the user took the photo for.
func sampleBilinear(source PhotoImage, fx, fy float64) RGB {
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx, ty := fx-float64(x0), fy-float64(y0)
	at := func(x, y int) RGB {
		return source.At(min(max(x, 0), source.Width-1), min(max(y, 0), source.Height-1))
	}
	mix := func(a, b, c, d uint8) uint8 {
		top := float64(a)*(1-tx) + float64(b)*tx
		bottom := float64(c)*(1-tx) + float64(d)*tx
		return rounded(top*(1-ty) + bottom*ty)
	}
	p00, p10, p01, p11 := at(x0, y0), at(x0+1, y0), at(x0, y0+1), at(x0+1, y0+1)
	return RGB{mix(p00.R, p10.R, p01.R, p11.R), mix(p00.G, p10.G, p01.G, p11.G), mix(p00.B, p10.B, p01.B, p11.B)}
}
