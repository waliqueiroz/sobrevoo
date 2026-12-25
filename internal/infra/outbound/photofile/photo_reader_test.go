package photofile_test

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/waliqueiroz/sobrevoo/internal/domain"
	"github.com/waliqueiroz/sobrevoo/internal/infra/outbound/photofile"
)

func Test_Reader_Read(t *testing.T) {
	red := color.NRGBA{R: 220, G: 30, B: 30, A: 255}
	blue := color.NRGBA{R: 30, G: 30, B: 220, A: 255}

	t.Run("should read the capture time in the recorded offset", func(t *testing.T) {
		// given
		dir := t.TempDir()
		exif := newEXIFBuilder().WithDateTime("2026:12:24 10:30:00").WithOffset("-03:00").Build()
		path := writePhotoFile(t, dir, "photo.jpg", jpegBytes(t, solidImage(8, 8, red), exif))

		// when
		photos, warnings, err := photofile.NewReader().Read([]string{path})

		// then
		require.NoError(t, err)
		assert.Empty(t, warnings)
		require.Len(t, photos, 1)
		assert.Equal(t, "photo.jpg", photos[0].Name)
		expected := time.Date(2026, 12, 24, 13, 30, 0, 0, time.UTC)
		assert.True(t, photos[0].TakenAt.Equal(expected), "taken at %v, want %v", photos[0].TakenAt, expected)
		_, offset := photos[0].TakenAt.Zone()
		assert.Equal(t, -3*3600, offset)
		assert.Equal(t, domain.PhotoTimeSourceOffset, photos[0].TimeSource)
		assert.False(t, photos[0].HasPosition)
	})

	t.Run("should read the capture time as local time when no offset is recorded", func(t *testing.T) {
		// given
		dir := t.TempDir()
		exif := newEXIFBuilder().WithDateTime("2026:12:24 10:30:00").Build()
		path := writePhotoFile(t, dir, "photo.jpg", jpegBytes(t, solidImage(8, 8, red), exif))

		// when
		photos, warnings, err := photofile.NewReader().Read([]string{path})

		// then
		require.NoError(t, err)
		assert.Empty(t, warnings)
		require.Len(t, photos, 1)
		expected := time.Date(2026, 12, 24, 10, 30, 0, 0, time.Local)
		assert.True(t, photos[0].TakenAt.Equal(expected), "taken at %v, want %v", photos[0].TakenAt, expected)
		assert.True(t, photos[0].TakenAt.Location() == time.Local)
		assert.Equal(t, domain.PhotoTimeSourceLocal, photos[0].TimeSource)
	})

	t.Run("should read the GPS date and time stamp as UTC when no offset is recorded", func(t *testing.T) {
		// given: wall clock 10:30 with no offset, GPS stamp 13:30 UTC —
		// the same instant in Bahia, but only the GPS stamp says so
		// without depending on this machine's time zone
		dir := t.TempDir()
		exif := newEXIFBuilder().WithDateTime("2026:12:24 10:30:00").
			WithGPSDateStamp("2026:12:24").
			WithGPSTimeStamp([3][2]uint32{{13, 1}, {30, 1}, {15, 2}}).
			Build()
		path := writePhotoFile(t, dir, "photo.jpg", jpegBytes(t, solidImage(8, 8, red), exif))

		// when
		photos, warnings, err := photofile.NewReader().Read([]string{path})

		// then
		require.NoError(t, err)
		assert.Empty(t, warnings)
		require.Len(t, photos, 1)
		expected := time.Date(2026, 12, 24, 13, 30, 7, 500*1000*1000, time.UTC)
		assert.True(t, photos[0].TakenAt.Equal(expected), "taken at %v, want %v", photos[0].TakenAt, expected)
		assert.Equal(t, domain.PhotoTimeSourceGPS, photos[0].TimeSource)
	})

	t.Run("should prefer the recorded offset over the GPS stamp", func(t *testing.T) {
		// given
		dir := t.TempDir()
		exif := newEXIFBuilder().WithDateTime("2026:12:24 10:30:00").WithOffset("-03:00").
			WithGPSDateStamp("2026:12:24").
			WithGPSTimeStamp([3][2]uint32{{20, 1}, {0, 1}, {0, 1}}).
			Build()
		path := writePhotoFile(t, dir, "photo.jpg", jpegBytes(t, solidImage(8, 8, red), exif))

		// when
		photos, _, err := photofile.NewReader().Read([]string{path})

		// then
		require.NoError(t, err)
		require.Len(t, photos, 1)
		expected := time.Date(2026, 12, 24, 13, 30, 0, 0, time.UTC)
		assert.True(t, photos[0].TakenAt.Equal(expected), "taken at %v, want %v", photos[0].TakenAt, expected)
	})

	t.Run("should use the GPS stamp when there is no DateTimeOriginal", func(t *testing.T) {
		// given
		dir := t.TempDir()
		exif := newEXIFBuilder().WithDateTime("").
			WithGPSDateStamp("2026:12:24").
			WithGPSTimeStamp([3][2]uint32{{13, 1}, {30, 1}, {0, 1}}).
			Build()
		path := writePhotoFile(t, dir, "photo.jpg", jpegBytes(t, solidImage(8, 8, red), exif))

		// when
		photos, warnings, err := photofile.NewReader().Read([]string{path})

		// then
		require.NoError(t, err)
		assert.Empty(t, warnings)
		require.Len(t, photos, 1)
		expected := time.Date(2026, 12, 24, 13, 30, 0, 0, time.UTC)
		assert.True(t, photos[0].TakenAt.Equal(expected), "taken at %v, want %v", photos[0].TakenAt, expected)
	})

	t.Run("should ignore an out-of-range GPS stamp and fall back to local time", func(t *testing.T) {
		// given
		dir := t.TempDir()
		exif := newEXIFBuilder().WithDateTime("2026:12:24 10:30:00").
			WithGPSDateStamp("2026:12:24").
			WithGPSTimeStamp([3][2]uint32{{25, 1}, {0, 1}, {0, 1}}).
			Build()
		path := writePhotoFile(t, dir, "photo.jpg", jpegBytes(t, solidImage(8, 8, red), exif))

		// when
		photos, _, err := photofile.NewReader().Read([]string{path})

		// then
		require.NoError(t, err)
		require.Len(t, photos, 1)
		expected := time.Date(2026, 12, 24, 10, 30, 0, 0, time.Local)
		assert.True(t, photos[0].TakenAt.Equal(expected), "taken at %v, want %v", photos[0].TakenAt, expected)
	})

	t.Run("should read a north and east GPS position as positive", func(t *testing.T) {
		// given
		dir := t.TempDir()
		exif := newEXIFBuilder().
			WithLatitude("N", [3][2]uint32{{23, 1}, {33, 1}, {0, 1}}).
			WithLongitude("E", [3][2]uint32{{46, 1}, {38, 1}, {24, 1}}).
			Build()
		path := writePhotoFile(t, dir, "photo.jpg", jpegBytes(t, solidImage(8, 8, red), exif))

		// when
		photos, _, err := photofile.NewReader().Read([]string{path})

		// then
		require.NoError(t, err)
		require.Len(t, photos, 1)
		assert.True(t, photos[0].HasPosition)
		assert.InDelta(t, 23.55, photos[0].Latitude, 1e-9)
		assert.InDelta(t, 46.64, photos[0].Longitude, 1e-9)
	})

	t.Run("should read a south and west GPS position as negative", func(t *testing.T) {
		// given
		dir := t.TempDir()
		exif := newEXIFBuilder().
			WithLatitude("S", [3][2]uint32{{23, 1}, {33, 1}, {0, 1}}).
			WithLongitude("W", [3][2]uint32{{46, 1}, {38, 1}, {24, 1}}).
			Build()
		path := writePhotoFile(t, dir, "photo.jpg", jpegBytes(t, solidImage(8, 8, red), exif))

		// when
		photos, _, err := photofile.NewReader().Read([]string{path})

		// then
		require.NoError(t, err)
		require.Len(t, photos, 1)
		assert.True(t, photos[0].HasPosition)
		assert.InDelta(t, -23.55, photos[0].Latitude, 1e-9)
		assert.InDelta(t, -46.64, photos[0].Longitude, 1e-9)
	})

	t.Run("should keep a photo whose GPS position is incomplete, without a position", func(t *testing.T) {
		// given
		dir := t.TempDir()
		exif := newEXIFBuilder().
			WithLatitude("S", [3][2]uint32{{23, 1}, {33, 1}, {0, 1}}).
			Build()
		path := writePhotoFile(t, dir, "photo.jpg", jpegBytes(t, solidImage(8, 8, red), exif))

		// when
		photos, warnings, err := photofile.NewReader().Read([]string{path})

		// then
		require.NoError(t, err)
		assert.Empty(t, warnings)
		require.Len(t, photos, 1)
		assert.False(t, photos[0].HasPosition)
	})

	t.Run("should apply EXIF orientation 6, turning the stored image upright", func(t *testing.T) {
		// given a stored image wider than tall, red on the left, blue on
		// the right, recorded as needing a quarter turn clockwise
		dir := t.TempDir()
		exif := newEXIFBuilder().WithOrientation(6).Build()
		path := writePhotoFile(t, dir, "photo.jpg", jpegBytes(t, halvesImage(16, 8, red, blue), exif))

		// when
		photos, _, err := photofile.NewReader().Read([]string{path})

		// then the image is taller than wide, the stored left (red) now on
		// top and the stored right (blue) below it
		require.NoError(t, err)
		require.Len(t, photos, 1)
		assert.Equal(t, 8, photos[0].Image.Width)
		assert.Equal(t, 16, photos[0].Image.Height)
		assert.Len(t, photos[0].Image.Pixels, 8*16)
		top := pixelAt(photos[0].Image, 4, 2)
		bottom := pixelAt(photos[0].Image, 4, 13)
		assert.Greater(t, int(top.R), 150)
		assert.Less(t, int(top.B), 100)
		assert.Greater(t, int(bottom.B), 150)
		assert.Less(t, int(bottom.R), 100)
	})

	t.Run("should read big-endian EXIF", func(t *testing.T) {
		// given
		dir := t.TempDir()
		exif := newEXIFBuilder().WithBigEndian().
			WithDateTime("2026:12:24 10:30:00").WithOffset("+02:00").
			WithOrientation(3).
			WithLatitude("N", [3][2]uint32{{10, 1}, {30, 1}, {0, 1}}).
			WithLongitude("E", [3][2]uint32{{20, 1}, {15, 1}, {0, 1}}).
			Build()
		path := writePhotoFile(t, dir, "photo.jpg", jpegBytes(t, solidImage(8, 4, red), exif))

		// when
		photos, warnings, err := photofile.NewReader().Read([]string{path})

		// then
		require.NoError(t, err)
		assert.Empty(t, warnings)
		require.Len(t, photos, 1)
		expected := time.Date(2026, 12, 24, 8, 30, 0, 0, time.UTC)
		assert.True(t, photos[0].TakenAt.Equal(expected), "taken at %v, want %v", photos[0].TakenAt, expected)
		assert.True(t, photos[0].HasPosition)
		assert.InDelta(t, 10.5, photos[0].Latitude, 1e-9)
		assert.InDelta(t, 20.25, photos[0].Longitude, 1e-9)
		assert.Equal(t, 8, photos[0].Image.Width)
		assert.Equal(t, 4, photos[0].Image.Height)
	})

	t.Run("should skip a JPEG without EXIF with a warning", func(t *testing.T) {
		// given
		dir := t.TempDir()
		path := writePhotoFile(t, dir, "photo.jpg", jpegBytes(t, solidImage(8, 8, red), nil))

		// when
		photos, warnings, err := photofile.NewReader().Read([]string{path})

		// then
		require.NoError(t, err)
		assert.Empty(t, photos)
		require.Len(t, warnings, 1)
		assert.Equal(t, "photo.jpg", warnings[0].Name)
		assert.Contains(t, warnings[0].Reason, "capture time")
	})

	t.Run("should skip a PNG without an eXIf chunk with a warning saying so", func(t *testing.T) {
		// given
		dir := t.TempDir()
		path := writePhotoFile(t, dir, "photo.png", pngBytes(t, solidImage(8, 8, red), nil))

		// when
		photos, warnings, err := photofile.NewReader().Read([]string{path})

		// then
		require.NoError(t, err)
		assert.Empty(t, photos)
		require.Len(t, warnings, 1)
		assert.Equal(t, "photo.png", warnings[0].Name)
		assert.Contains(t, warnings[0].Reason, "PNG")
		assert.Contains(t, warnings[0].Reason, "capture time")
	})

	t.Run("should read a PNG that carries an eXIf chunk, pixel for pixel", func(t *testing.T) {
		// given
		dir := t.TempDir()
		exif := newEXIFBuilder().WithOffset("-03:00").Build()
		path := writePhotoFile(t, dir, "photo.png", pngBytes(t, halvesImage(4, 2, red, blue), exif))

		// when
		photos, warnings, err := photofile.NewReader().Read([]string{path})

		// then
		require.NoError(t, err)
		assert.Empty(t, warnings)
		require.Len(t, photos, 1)
		assert.Equal(t, 4, photos[0].Image.Width)
		assert.Equal(t, 2, photos[0].Image.Height)
		assert.Equal(t, domain.RGB{R: 220, G: 30, B: 30}, pixelAt(photos[0].Image, 0, 0))
		assert.Equal(t, domain.RGB{R: 30, G: 30, B: 220}, pixelAt(photos[0].Image, 3, 1))
	})

	t.Run("should read a directory in alphabetical order, ignoring other files and subdirectories", func(t *testing.T) {
		// given
		dir := t.TempDir()
		exif := newEXIFBuilder().Build()
		writePhotoFile(t, dir, "e.JPG", jpegBytes(t, solidImage(8, 8, red), exif))
		writePhotoFile(t, dir, "c.txt", []byte("not a photo"))
		writePhotoFile(t, dir, "a.jpg", jpegBytes(t, solidImage(8, 8, red), exif))
		writePhotoFile(t, dir, "d.jpeg", jpegBytes(t, solidImage(8, 8, red), exif))
		writePhotoFile(t, dir, "b.png", pngBytes(t, solidImage(8, 8, red), nil))
		sub := filepath.Join(dir, "sub")
		require.NoError(t, os.Mkdir(sub, 0o755))
		writePhotoFile(t, sub, "inner.jpg", jpegBytes(t, solidImage(8, 8, red), exif))

		// when
		photos, warnings, err := photofile.NewReader().Read([]string{dir})

		// then
		require.NoError(t, err)
		require.Len(t, photos, 3)
		assert.Equal(t, "a.jpg", photos[0].Name)
		assert.Equal(t, "d.jpeg", photos[1].Name)
		assert.Equal(t, "e.JPG", photos[2].Name)
		require.Len(t, warnings, 1)
		assert.Equal(t, "b.png", warnings[0].Name)
	})

	t.Run("should keep the order the paths were given in", func(t *testing.T) {
		// given
		dir := t.TempDir()
		exif := newEXIFBuilder().Build()
		last := writePhotoFile(t, dir, "z.jpg", jpegBytes(t, solidImage(8, 8, red), exif))
		first := writePhotoFile(t, dir, "a.jpg", jpegBytes(t, solidImage(8, 8, red), exif))

		// when
		photos, _, err := photofile.NewReader().Read([]string{last, first})

		// then
		require.NoError(t, err)
		require.Len(t, photos, 2)
		assert.Equal(t, "z.jpg", photos[0].Name)
		assert.Equal(t, "a.jpg", photos[1].Name)
	})

	t.Run("should error on a path that does not exist, naming it", func(t *testing.T) {
		// given
		missing := filepath.Join(t.TempDir(), "missing.jpg")

		// when
		photos, warnings, err := photofile.NewReader().Read([]string{missing})

		// then
		require.Error(t, err)
		assert.Contains(t, err.Error(), missing)
		assert.Empty(t, photos)
		assert.Empty(t, warnings)
	})

	t.Run("should error on a given file that cannot be read, naming it", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root reads regardless of permissions")
		}
		// given
		dir := t.TempDir()
		exif := newEXIFBuilder().Build()
		path := writePhotoFile(t, dir, "photo.jpg", jpegBytes(t, solidImage(8, 8, red), exif))
		require.NoError(t, os.Chmod(path, 0o000))

		// when
		_, _, err := photofile.NewReader().Read([]string{path})

		// then
		require.Error(t, err)
		assert.Contains(t, err.Error(), path)
	})

	t.Run("should skip an unreadable file in a directory with a warning and read the rest", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root reads regardless of permissions")
		}
		// given
		dir := t.TempDir()
		exif := newEXIFBuilder().Build()
		unreadable := writePhotoFile(t, dir, "a.jpg", jpegBytes(t, solidImage(8, 8, red), exif))
		require.NoError(t, os.Chmod(unreadable, 0o000))
		writePhotoFile(t, dir, "b.jpg", jpegBytes(t, solidImage(8, 8, red), exif))

		// when
		photos, warnings, err := photofile.NewReader().Read([]string{dir})

		// then
		require.NoError(t, err)
		require.Len(t, photos, 1)
		assert.Equal(t, "b.jpg", photos[0].Name)
		require.Len(t, warnings, 1)
		assert.Equal(t, "a.jpg", warnings[0].Name)
	})

	t.Run("should skip a corrupt file with a supported extension with a warning", func(t *testing.T) {
		// given
		dir := t.TempDir()
		path := writePhotoFile(t, dir, "broken.jpg", []byte("this is not a JPEG at all"))

		// when
		photos, warnings, err := photofile.NewReader().Read([]string{path})

		// then
		require.NoError(t, err)
		assert.Empty(t, photos)
		require.Len(t, warnings, 1)
		assert.Equal(t, "broken.jpg", warnings[0].Name)
		assert.Contains(t, warnings[0].Reason, "decode")
	})

	t.Run("should skip a photo whose EXIF points outside the file, without panicking", func(t *testing.T) {
		// given a TIFF header whose first IFD is far beyond the block
		dir := t.TempDir()
		tiff := []byte{'I', 'I', 42, 0, 0xF0, 0xFF, 0xFF, 0xFF}
		path := writePhotoFile(t, dir, "photo.jpg", jpegBytes(t, solidImage(8, 8, red), tiff))

		// when
		photos, warnings, err := photofile.NewReader().Read([]string{path})

		// then
		require.NoError(t, err)
		assert.Empty(t, photos)
		require.Len(t, warnings, 1)
		assert.Contains(t, warnings[0].Reason, "capture time")
	})

	t.Run("should refuse a given file that is not a JPEG or PNG", func(t *testing.T) {
		// given
		dir := t.TempDir()
		path := writePhotoFile(t, dir, "photo.heic", []byte("whatever"))

		// when
		photos, warnings, err := photofile.NewReader().Read([]string{path})

		// then
		require.ErrorIs(t, err, domain.ErrPhotoPathInvalid)
		assert.Contains(t, err.Error(), "photo.heic")
		assert.Empty(t, photos)
		assert.Empty(t, warnings)
	})

	t.Run("should reduce the longest side to 2048 pixels, keeping the proportion", func(t *testing.T) {
		// given
		dir := t.TempDir()
		exif := newEXIFBuilder().Build()
		path := writePhotoFile(t, dir, "big.png", pngBytes(t, solidImage(3000, 1000, red), exif))

		// when
		photos, warnings, err := photofile.NewReader().Read([]string{path})

		// then
		require.NoError(t, err)
		assert.Empty(t, warnings)
		require.Len(t, photos, 1)
		assert.Equal(t, 2048, photos[0].Image.Width)
		assert.Equal(t, 683, photos[0].Image.Height)
		assert.Len(t, photos[0].Image.Pixels, 2048*683)
		assert.Equal(t, domain.RGB{R: 220, G: 30, B: 30}, pixelAt(photos[0].Image, 1024, 341))
	})

	t.Run("should reduce by averaging each box of source pixels", func(t *testing.T) {
		// given alternating black and white columns, twice the kept width:
		// every kept pixel covers one black and one white column
		dir := t.TempDir()
		exif := newEXIFBuilder().Build()
		path := writePhotoFile(t, dir, "stripes.png", pngBytes(t, stripedImage(4096, 2), exif))

		// when
		photos, _, err := photofile.NewReader().Read([]string{path})

		// then
		require.NoError(t, err)
		require.Len(t, photos, 1)
		assert.Equal(t, 2048, photos[0].Image.Width)
		assert.Equal(t, 1, photos[0].Image.Height)
		assert.Equal(t, domain.RGB{R: 128, G: 128, B: 128}, pixelAt(photos[0].Image, 0, 0))
		assert.Equal(t, domain.RGB{R: 128, G: 128, B: 128}, pixelAt(photos[0].Image, 2047, 0))
	})
}

func pixelAt(img domain.PhotoImage, x, y int) domain.RGB {
	return img.Pixels[y*img.Width+x]
}

func writePhotoFile(t *testing.T, dir, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(dir, name)
	require.NoError(t, os.WriteFile(path, data, 0o644))
	return path
}

func solidImage(width, height int, fill color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = fill.R, fill.G, fill.B, fill.A
	}
	return img
}

func halvesImage(width, height int, left, right color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			fill := left
			if x >= width/2 {
				fill = right
			}
			i := img.PixOffset(x, y)
			img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = fill.R, fill.G, fill.B, fill.A
		}
	}
	return img
}

func stripedImage(width, height int) *image.NRGBA {
	black := color.NRGBA{A: 255}
	white := color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			fill := black
			if x%2 == 1 {
				fill = white
			}
			i := img.PixOffset(x, y)
			img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = fill.R, fill.G, fill.B, fill.A
		}
	}
	return img
}

// jpegBytes encodes img as a JPEG and, when tiff is given, injects it as the
// EXIF APP1 segment right after the start-of-image marker, the way a camera
// writes it.
func jpegBytes(t *testing.T, img image.Image, tiff []byte) []byte {
	t.Helper()
	var encoded bytes.Buffer
	require.NoError(t, jpeg.Encode(&encoded, img, &jpeg.Options{Quality: 95}))
	data := encoded.Bytes()
	if tiff == nil {
		return data
	}
	require.Equal(t, []byte{0xFF, 0xD8}, data[:2])

	payload := append([]byte("Exif\x00\x00"), tiff...)
	segment := []byte{0xFF, 0xE1, byte((len(payload) + 2) >> 8), byte(len(payload) + 2)}
	segment = append(segment, payload...)

	out := append([]byte{}, data[:2]...)
	out = append(out, segment...)
	out = append(out, data[2:]...)
	return out
}

// pngBytes encodes img as a PNG and, when tiff is given, injects it as an
// eXIf chunk right after the IHDR chunk.
func pngBytes(t *testing.T, img image.Image, tiff []byte) []byte {
	t.Helper()
	var encoded bytes.Buffer
	require.NoError(t, png.Encode(&encoded, img))
	data := encoded.Bytes()
	if tiff == nil {
		return data
	}

	// Signature (8) + IHDR chunk (4 length + 4 kind + 13 content + 4 CRC).
	const afterIHDR = 8 + 25
	require.Greater(t, len(data), afterIHDR)

	chunk := make([]byte, 0, len(tiff)+12)
	chunk = binary.BigEndian.AppendUint32(chunk, uint32(len(tiff)))
	chunk = append(chunk, "eXIf"...)
	chunk = append(chunk, tiff...)
	chunk = binary.BigEndian.AppendUint32(chunk, crc32.ChecksumIEEE(chunk[4:]))

	out := append([]byte{}, data[:afterIHDR]...)
	out = append(out, chunk...)
	out = append(out, data[afterIHDR:]...)
	return out
}

// exifBuilder builds a TIFF block by hand — IFD0, Exif IFD and GPS IFD with
// their values inline or in a data area after the IFDs — so tests can record
// exactly the EXIF a scenario needs. It starts from a photo taken at a known
// time, with nothing else recorded.
type exifBuilder struct {
	bigEndian    bool
	orientation  int
	dateTime     string
	offset       string
	latitudeRef  string
	latitude     [3][2]uint32
	hasLatitude  bool
	longitudeRef string
	longitude    [3][2]uint32
	hasLongitude bool
	gpsDate      string
	gpsTime      [3][2]uint32
	hasGPSTime   bool
}

func newEXIFBuilder() *exifBuilder {
	return &exifBuilder{dateTime: "2026:12:24 10:30:00"}
}

func (b *exifBuilder) WithBigEndian() *exifBuilder {
	b.bigEndian = true
	return b
}

func (b *exifBuilder) WithOrientation(orientation int) *exifBuilder {
	b.orientation = orientation
	return b
}

func (b *exifBuilder) WithDateTime(dateTime string) *exifBuilder {
	b.dateTime = dateTime
	return b
}

func (b *exifBuilder) WithOffset(offset string) *exifBuilder {
	b.offset = offset
	return b
}

func (b *exifBuilder) WithLatitude(ref string, degreesMinutesSeconds [3][2]uint32) *exifBuilder {
	b.latitudeRef, b.latitude, b.hasLatitude = ref, degreesMinutesSeconds, true
	return b
}

func (b *exifBuilder) WithLongitude(ref string, degreesMinutesSeconds [3][2]uint32) *exifBuilder {
	b.longitudeRef, b.longitude, b.hasLongitude = ref, degreesMinutesSeconds, true
	return b
}

func (b *exifBuilder) WithGPSDateStamp(date string) *exifBuilder {
	b.gpsDate = date
	return b
}

func (b *exifBuilder) WithGPSTimeStamp(hoursMinutesSeconds [3][2]uint32) *exifBuilder {
	b.gpsTime, b.hasGPSTime = hoursMinutesSeconds, true
	return b
}

// rawEntry is one IFD entry before serialization: its value as raw bytes in
// the block's byte order.
type rawEntry struct {
	tag   uint16
	kind  uint16
	count uint32
	value []byte
}

func (b *exifBuilder) Build() []byte {
	var order binary.AppendByteOrder = binary.LittleEndian
	mark := "II"
	if b.bigEndian {
		order = binary.BigEndian
		mark = "MM"
	}
	u16 := func(value uint16) []byte { return order.AppendUint16(nil, value) }
	u32 := func(value uint32) []byte { return order.AppendUint32(nil, value) }
	ascii := func(tag uint16, text string) rawEntry {
		value := append([]byte(text), 0)
		return rawEntry{tag: tag, kind: 2, count: uint32(len(value)), value: value}
	}
	rationals := func(tag uint16, parts [3][2]uint32) rawEntry {
		var value []byte
		for _, part := range parts {
			value = order.AppendUint32(value, part[0])
			value = order.AppendUint32(value, part[1])
		}
		return rawEntry{tag: tag, kind: 5, count: 3, value: value}
	}

	var exifEntries []rawEntry
	if b.dateTime != "" {
		exifEntries = append(exifEntries, ascii(0x9003, b.dateTime))
	}
	if b.offset != "" {
		exifEntries = append(exifEntries, ascii(0x9011, b.offset))
	}

	var gpsEntries []rawEntry
	if b.hasLatitude {
		gpsEntries = append(gpsEntries, ascii(0x0001, b.latitudeRef), rationals(0x0002, b.latitude))
	}
	if b.hasLongitude {
		gpsEntries = append(gpsEntries, ascii(0x0003, b.longitudeRef), rationals(0x0004, b.longitude))
	}
	if b.hasGPSTime {
		gpsEntries = append(gpsEntries, rationals(0x0007, b.gpsTime))
	}
	if b.gpsDate != "" {
		gpsEntries = append(gpsEntries, ascii(0x001D, b.gpsDate))
	}

	ifd0Count := 0
	if b.orientation != 0 {
		ifd0Count++
	}
	if len(exifEntries) > 0 {
		ifd0Count++
	}
	if len(gpsEntries) > 0 {
		ifd0Count++
	}

	ifdSize := func(count int) int { return 2 + count*12 + 4 }
	cursor := 8 + ifdSize(ifd0Count)
	exifOffset := cursor
	if len(exifEntries) > 0 {
		cursor += ifdSize(len(exifEntries))
	}
	gpsOffset := cursor
	if len(gpsEntries) > 0 {
		cursor += ifdSize(len(gpsEntries))
	}
	dataStart := cursor

	var ifd0Entries []rawEntry
	if b.orientation != 0 {
		ifd0Entries = append(ifd0Entries, rawEntry{tag: 0x0112, kind: 3, count: 1, value: u16(uint16(b.orientation))})
	}
	if len(exifEntries) > 0 {
		ifd0Entries = append(ifd0Entries, rawEntry{tag: 0x8769, kind: 4, count: 1, value: u32(uint32(exifOffset))})
	}
	if len(gpsEntries) > 0 {
		ifd0Entries = append(ifd0Entries, rawEntry{tag: 0x8825, kind: 4, count: 1, value: u32(uint32(gpsOffset))})
	}

	var external []byte
	writeIFD := func(entries []rawEntry) []byte {
		if len(entries) == 0 {
			return nil
		}
		out := u16(uint16(len(entries)))
		for _, entry := range entries {
			out = append(out, u16(entry.tag)...)
			out = append(out, u16(entry.kind)...)
			out = append(out, u32(entry.count)...)
			if len(entry.value) <= 4 {
				field := append([]byte{}, entry.value...)
				for len(field) < 4 {
					field = append(field, 0)
				}
				out = append(out, field...)
			} else {
				out = append(out, u32(uint32(dataStart+len(external)))...)
				external = append(external, entry.value...)
				if len(external)%2 == 1 {
					external = append(external, 0)
				}
			}
		}
		return append(out, u32(0)...) // no next IFD
	}

	out := append([]byte(mark), u16(42)...)
	out = append(out, u32(8)...)
	out = append(out, writeIFD(ifd0Entries)...)
	out = append(out, writeIFD(exifEntries)...)
	out = append(out, writeIFD(gpsEntries)...)
	out = append(out, external...)
	return out
}
