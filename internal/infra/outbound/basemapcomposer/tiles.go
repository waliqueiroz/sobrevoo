package basemapcomposer

import (
	"bytes"
	"image"
	"image/png"
	"math"
)

// pyramid is the canvas at successive halvings, so a tile of a low level is
// sampled from a level already near its size instead of averaging the whole
// canvas again for every pixel. Level 0 is the canvas itself.
type pyramid struct {
	levels []*image.RGBA
}

// pyramidOf halves the canvas until it is no bigger than a tile.
func pyramidOf(canvas *image.RGBA) pyramid {
	levels := []*image.RGBA{canvas}
	for {
		last := levels[len(levels)-1].Bounds()
		if last.Dx() <= tileSize && last.Dy() <= tileSize {
			return pyramid{levels: levels}
		}
		levels = append(levels, halve(levels[len(levels)-1]))
	}
}

// halve is the image at half size, each pixel the average of the two by two
// below it (the edge repeats where the size is odd).
func halve(source *image.RGBA) *image.RGBA {
	bounds := source.Bounds()
	width, height := (bounds.Dx()+1)/2, (bounds.Dy()+1)/2
	halved := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			var sum [4]int
			for dy := 0; dy < 2; dy++ {
				for dx := 0; dx < 2; dx++ {
					offset := source.PixOffset(
						min(bounds.Max.X-1, bounds.Min.X+2*x+dx),
						min(bounds.Max.Y-1, bounds.Min.Y+2*y+dy))
					for channel := 0; channel < 4; channel++ {
						sum[channel] += int(source.Pix[offset+channel])
					}
				}
			}
			offset := halved.PixOffset(x, y)
			for channel := 0; channel < 4; channel++ {
				halved.Pix[offset+channel] = uint8((sum[channel] + 2) / 4)
			}
		}
	}
	return halved
}

// pyramidLevel is the level to sample a tile boxWidth canvas pixels wide
// from: the coarsest level whose pixels are still no coarser than the
// tile's own, held to the levels there are. Floor, not round: a level one
// step too coarse has already averaged away detail the tile could show.
func pyramidLevel(boxWidth float64, levels int) int {
	level := int(math.Floor(math.Log2(boxWidth / tileSize)))
	return min(levels-1, max(0, level))
}

// tilePNG cuts the tile (zoom, x, y) of the XYZ scheme out of the canvas
// and encodes it as a PNG. The part of a tile reaching past the canvas —
// the declared bounds are the tiles' extent, a little wider than the area —
// repeats the canvas edge, so no tile has a black or transparent fringe.
func (p pyramid) tilePNG(projection projection, zoom, x, y int) ([]byte, error) {
	// The tile's extent in EPSG:3857 meters.
	size := 2 * math.Pi * earthRadiusMeters / float64(int(1)<<zoom)
	west := -math.Pi*earthRadiusMeters + float64(x)*size
	north := math.Pi*earthRadiusMeters - float64(y)*size

	// The same extent in canvas pixels.
	boxX := (west - projection.west) / (projection.east - projection.west) * float64(projection.width)
	boxY := (projection.north - north) / (projection.north - projection.south) * float64(projection.height)
	boxWidth := size / (projection.east - projection.west) * float64(projection.width)
	boxHeight := size / (projection.north - projection.south) * float64(projection.height)

	// Sample from the pyramid level whose pixels are closest to the tile's
	// without being coarser than them: each halving doubles the ground a
	// pixel covers, and rounding up would sample a level up to twice as
	// coarse as the tile, blurring detail the canvas has.
	level := pyramidLevel(boxWidth, len(p.levels))
	source := p.levels[level]
	scale := float64(int(1) << level)

	tile := image.NewRGBA(image.Rect(0, 0, tileSize, tileSize))
	for row := 0; row < tileSize; row++ {
		sourceY := (boxY+(float64(row)+0.5)*boxHeight/tileSize)/scale - 0.5
		for column := 0; column < tileSize; column++ {
			sourceX := (boxX+(float64(column)+0.5)*boxWidth/tileSize)/scale - 0.5
			sampleBilinear(source, sourceX, sourceY, tile.Pix[tile.PixOffset(column, row):])
		}
	}

	var encoded bytes.Buffer
	if err := png.Encode(&encoded, tile); err != nil {
		return nil, err
	}
	return encoded.Bytes(), nil
}

// sampleBilinear writes the color of source at the fractional position
// (x, y) into destination's four bytes, interpolating the four pixels
// around it and holding the position to the image, so the edge repeats.
func sampleBilinear(source *image.RGBA, x, y float64, destination []uint8) {
	bounds := source.Bounds()
	x = math.Min(float64(bounds.Dx()-1), math.Max(0, x))
	y = math.Min(float64(bounds.Dy()-1), math.Max(0, y))
	x0, y0 := int(math.Floor(x)), int(math.Floor(y))
	x1, y1 := min(bounds.Dx()-1, x0+1), min(bounds.Dy()-1, y0+1)
	fractionX, fractionY := x-float64(x0), y-float64(y0)

	offsets := [4]int{
		source.PixOffset(bounds.Min.X+x0, bounds.Min.Y+y0),
		source.PixOffset(bounds.Min.X+x1, bounds.Min.Y+y0),
		source.PixOffset(bounds.Min.X+x0, bounds.Min.Y+y1),
		source.PixOffset(bounds.Min.X+x1, bounds.Min.Y+y1),
	}
	weights := [4]float64{
		(1 - fractionX) * (1 - fractionY),
		fractionX * (1 - fractionY),
		(1 - fractionX) * fractionY,
		fractionX * fractionY,
	}
	for channel := 0; channel < 4; channel++ {
		value := 0.0
		for corner := 0; corner < 4; corner++ {
			value += weights[corner] * float64(source.Pix[offsets[corner]+channel])
		}
		destination[channel] = clampByte(value)
	}
}
