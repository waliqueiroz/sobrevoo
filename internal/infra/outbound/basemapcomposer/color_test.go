package basemapcomposer

import (
	"context"
	"image"
	"image/color"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/waliqueiroz/sobrevoo/internal/domain"
)

// canvasOfPixels is a canvas holding the given pixels in one row.
func canvasOfPixels(pixels ...color.RGBA) *image.RGBA {
	canvas := image.NewRGBA(image.Rect(0, 0, len(pixels), 1))
	for x, pixel := range pixels {
		canvas.SetRGBA(x, 0, pixel)
	}
	return canvas
}

// gradientCanvas is a canvas of 1001 pixels whose red channel runs 50 to
// 150, green 60 to 160 and blue 80 to 180 — the washed-out, blue-shifted
// range of a raw CBERS-4A scene — so the 2nd and 98th percentiles of each
// channel are known: 52 and 148 for red, 62 and 158 for green, 82 and 178
// for blue.
func gradientCanvas() *image.RGBA {
	canvas := image.NewRGBA(image.Rect(0, 0, 1001, 1))
	for x := range 1001 {
		step := uint8(x / 10)
		canvas.SetRGBA(x, 0, color.RGBA{R: 50 + step, G: 60 + step, B: 80 + step, A: 255})
	}
	return canvas
}

func Test_correctCBERSColor(t *testing.T) {
	t.Run("should stretch each channel between its percentiles and raise saturation", func(t *testing.T) {
		// given
		canvas := gradientCanvas()

		// when
		correctCBERSColor(canvas)

		// then the middle pixel (100, 110, 130) stretches to about
		// (128, 128, 128) — each channel halfway between its percentiles —
		// and saturation around that luminance keeps it there
		middle := canvas.RGBAAt(500, 0)
		assert.InDelta(t, 128, middle.R, 2)
		assert.InDelta(t, 128, middle.G, 2)
		assert.InDelta(t, 128, middle.B, 2)

		// and the darkest pixel is pushed to black, the brightest to white
		darkest := canvas.RGBAAt(0, 0)
		assert.Equal(t, uint8(0), darkest.R)
		brightest := canvas.RGBAAt(1000, 0)
		assert.Equal(t, uint8(255), brightest.B)
	})

	t.Run("should separate the channels of a colored pixel by the saturation factor", func(t *testing.T) {
		// given a canvas of one repeated color, so every channel is flat
		// and only the saturation step acts
		pixels := make([]color.RGBA, 101)
		for i := range pixels {
			pixels[i] = color.RGBA{R: 100, G: 120, B: 90, A: 255}
		}
		canvas := canvasOfPixels(pixels...)

		// when
		correctCBERSColor(canvas)

		// then luminance is 0.299*100 + 0.587*120 + 0.114*90 = 110.6, and
		// each channel moves 1.6 times as far from it
		got := canvas.RGBAAt(0, 0)
		assert.InDelta(t, 94, got.R, 1)
		assert.InDelta(t, 126, got.G, 1)
		assert.InDelta(t, 78, got.B, 1)
	})

	t.Run("should keep black nodata black and out of the percentiles", func(t *testing.T) {
		// given half the canvas nodata
		canvas := gradientCanvas()
		for x := range 500 {
			canvas.SetRGBA(x, 0, color.RGBA{A: 255})
		}

		// when
		correctCBERSColor(canvas)

		// then
		assert.Equal(t, color.RGBA{A: 255}, canvas.RGBAAt(0, 0))
		assert.NotEqual(t, color.RGBA{A: 255}, canvas.RGBAAt(1000, 0))
	})

	t.Run("should leave an all-nodata canvas as it is", func(t *testing.T) {
		// given
		canvas := canvasOfPixels(color.RGBA{A: 255}, color.RGBA{A: 255})

		// when
		correctCBERSColor(canvas)

		// then
		assert.Equal(t, color.RGBA{A: 255}, canvas.RGBAAt(0, 0))
		assert.Equal(t, color.RGBA{A: 255}, canvas.RGBAAt(1, 0))
	})
}

func Test_Composer_Compose_Imagery(t *testing.T) {
	compose := func(t *testing.T, imagery domain.ImagerySource) string {
		t.Helper()
		destination := filepath.Join(t.TempDir(), "map.mbtiles")
		err := New().Compose(context.Background(), domain.ComposeRequest{
			Name:          "itaquara",
			Style:         domain.BuildStyleSatellite,
			Imagery:       imagery,
			Area:          testArea,
			BaseImagePath: baseImageSized(t, color.NRGBA{R: 100, G: 120, B: 90, A: 255}, 512, 384),
			Destination:   destination,
			Attribution:   "test",
		})
		require.NoError(t, err)
		return destination
	}

	original := color.NRGBA{R: 100, G: 120, B: 90, A: 255}
	corrected := color.NRGBA{R: 94, G: 126, B: 78, A: 255}

	t.Run("should correct the color of a CBERS canvas", func(t *testing.T) {
		// given / when
		pixels := tilePixels(t, openMBTiles(t, compose(t, domain.ImageryCBERS)), 14)

		// then the flat color moved by the saturation step, as in
		// Test_correctCBERSColor, and none of it is left as warped
		assert.True(t, hasPixel(pixels, func(pixel color.NRGBA) bool { return pixel == corrected }))
		assert.False(t, hasPixel(pixels, func(pixel color.NRGBA) bool { return pixel == original }))
	})

	t.Run("should leave a Sentinel canvas exactly as warped", func(t *testing.T) {
		// given / when
		pixels := tilePixels(t, openMBTiles(t, compose(t, domain.ImagerySentinel)), 14)

		// then
		assert.True(t, hasPixel(pixels, func(pixel color.NRGBA) bool { return pixel == original }))
		assert.False(t, hasPixel(pixels, func(pixel color.NRGBA) bool { return pixel == corrected }))
	})
}
