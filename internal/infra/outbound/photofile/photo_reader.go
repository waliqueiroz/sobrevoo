// Package photofile implements the outbound adapter that reads the user's
// photos (JPEG and PNG files) for the flight: each photo's capture time and,
// when the file carries it, its GPS position, plus its pixels with the EXIF
// orientation applied and the longest side reduced to at most 2048 pixels.
//
// A photo is placed on the track by its capture time, so a file without a
// usable EXIF capture time is never guessed at: it is skipped with a
// warning. When the file carries OffsetTimeOriginal, DateTimeOriginal is
// read in that offset; without a usable offset, the GPS date/time stamp
// (recorded in UTC) is the capture time when present; otherwise the
// recorded wall-clock time is interpreted as local time on this machine
// (time.Local), which is right when the photos are read in the time zone
// they were taken in. PNG files
// have no standard EXIF here: only an eXIf chunk, when present, gives a PNG
// a capture time; a PNG without one is skipped with a warning saying so.
package photofile

import (
	"bytes"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/waliqueiroz/sobrevoo/internal/domain"
)

// maxSide is the longest side, in pixels, a photo's image is kept at. A card
// on a video frame never needs more, and the bound keeps a folder of
// full-resolution photos from costing full-resolution memory.
const maxSide = 2048

// maxPixels refuses, with a warning, an image claiming more pixels than any
// camera makes, before decoding it can allocate for the claim.
const maxPixels = 512_000_000

// Reader implements domain.PhotoReader over the filesystem.
type Reader struct{}

// NewReader creates a Reader.
func NewReader() Reader {
	return Reader{}
}

var _ domain.PhotoReader = Reader{}

// Read reads the photos at paths, in the order given. A path may be a photo
// file or a directory; a directory contributes its .jpg, .jpeg and .png
// files (any case) in alphabetical order, without recursing, and other files
// in it are ignored silently. A path that does not exist or cannot be read
// is an error naming the path, and nothing is returned. A file that cannot
// be used as a photo — not an image, or without a usable capture time — is
// skipped with a warning, in the order the files were met.
func (Reader) Read(paths []string) ([]domain.Photo, []domain.PhotoWarning, error) {
	var (
		photos   []domain.Photo
		warnings []domain.PhotoWarning
		seen     = make(map[string]bool)
	)

	for _, path := range paths {
		files, warning, err := collectFiles(path)
		if err != nil {
			return nil, nil, err
		}
		if warning != nil {
			warnings = append(warnings, *warning)
		}

		for _, file := range files {
			// The same photo pointed at twice — by file and by its
			// directory, say — enters once.
			if absolute, err := filepath.Abs(file.path); err == nil {
				if seen[absolute] {
					continue
				}
				seen[absolute] = true
			}
			photo, warning, err := readPhoto(file)
			if err != nil {
				return nil, nil, err
			}
			if warning != nil {
				warnings = append(warnings, *warning)
				continue
			}
			photos = append(photos, photo)
		}
	}

	return photos, warnings, nil
}

// collectedFile is a photo file to read, and whether the user pointed at it
// directly (rather than at the directory holding it). The difference decides
// what an unreadable file means: a path the user gave that cannot be read
// is an error, while one unreadable file among a directory's photos is a
// warning and the rest still read.
type collectedFile struct {
	path     string
	explicit bool
}

// collectFiles expands one given path into the photo files it stands for: the
// file itself, or the photo files directly inside a directory, in
// alphabetical order. A given file of an unsupported kind is an error
// (ErrPhotoPathInvalid): the user pointed at it, so they are told plainly,
// unlike an unsupported file merely sitting in a directory.
func collectFiles(path string) ([]collectedFile, *domain.PhotoWarning, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %s: %v", domain.ErrPhotoPathInvalid, path, err)
	}

	if !info.IsDir() {
		if !supportedExtension(path) {
			return nil, nil, fmt.Errorf("%w: %s is not a JPEG or PNG photo; convert it to JPEG first", domain.ErrPhotoPathInvalid, path)
		}
		return []collectedFile{{path: path, explicit: true}}, nil, nil
	}

	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %s: %v", domain.ErrPhotoPathInvalid, path, err)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })

	var files []collectedFile
	for _, entry := range entries {
		if entry.IsDir() || !supportedExtension(entry.Name()) {
			continue
		}
		files = append(files, collectedFile{path: filepath.Join(path, entry.Name())})
	}
	return files, nil, nil
}

func supportedExtension(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".jpg", ".jpeg", ".png":
		return true
	default:
		return false
	}
}

// readPhoto reads one photo file. An error is only for a file the user
// pointed at that cannot be read at all; anything else that keeps a file
// from being a usable photo is a warning.
func readPhoto(file collectedFile) (domain.Photo, *domain.PhotoWarning, error) {
	path := file.path
	name := filepath.Base(path)
	skip := func(reason string) (domain.Photo, *domain.PhotoWarning, error) {
		return domain.Photo{}, &domain.PhotoWarning{Name: name, Reason: reason}, nil
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if file.explicit {
			return domain.Photo{}, nil, fmt.Errorf("reading photo %s: %w", path, err)
		}
		return skip(fmt.Sprintf("cannot read file (%v); skipped", err))
	}

	isPNG := strings.EqualFold(filepath.Ext(path), ".png")

	var (
		meta     exifData
		hasEXIF  bool
		decoded  image.Image
		decodeAs string
	)
	if isPNG {
		meta, hasEXIF = pngEXIF(data)
		decodeAs = "PNG"
		decoded, err = decodePNG(data)
	} else {
		meta, hasEXIF = jpegEXIF(data)
		decodeAs = "JPEG"
		decoded, err = decodeJPEG(data)
	}
	if err != nil {
		return skip(fmt.Sprintf("cannot decode as %s (%v); skipped", decodeAs, err))
	}

	takenAt, timeSource, ok := meta.captureTime()
	if !ok {
		if isPNG && !hasEXIF {
			return skip("PNG without an EXIF capture time (no eXIf chunk); skipped")
		}
		return skip("no usable EXIF capture time (DateTimeOriginal); skipped")
	}

	photo := domain.Photo{
		Name:        name,
		TakenAt:     takenAt,
		TimeSource:  timeSource,
		HasPosition: meta.hasPosition,
		Latitude:    meta.latitude,
		Longitude:   meta.longitude,
		Image:       orient(toPhotoImage(decoded), meta.orientation),
	}
	return photo, nil, nil
}

func decodeJPEG(data []byte) (image.Image, error) {
	config, err := jpeg.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if err := checkSize(config.Width, config.Height); err != nil {
		return nil, err
	}
	return jpeg.Decode(bytes.NewReader(data))
}

func decodePNG(data []byte) (image.Image, error) {
	config, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if err := checkSize(config.Width, config.Height); err != nil {
		return nil, err
	}
	return png.Decode(bytes.NewReader(data))
}

func checkSize(width, height int) error {
	if width <= 0 || height <= 0 {
		return fmt.Errorf("image has no pixels (%dx%d)", width, height)
	}
	if int64(width)*int64(height) > maxPixels {
		return fmt.Errorf("image is implausibly large (%dx%d)", width, height)
	}
	return nil
}

// toPhotoImage converts a decoded image to row-major RGB pixels, reduced by
// box averaging so the longest side is at most maxSide. A smaller image is
// kept pixel for pixel.
func toPhotoImage(decoded image.Image) domain.PhotoImage {
	bounds := decoded.Bounds()
	width, height := bounds.Dx(), bounds.Dy()

	// One pass through NRGBA gives plain, unpremultiplied channels whatever
	// the decoded format (YCbCr for JPEG, paletted or gray for PNG, ...).
	plain := image.NewNRGBA(image.Rect(0, 0, width, height))
	draw.Draw(plain, plain.Bounds(), decoded, bounds.Min, draw.Src)
	at := func(x, y int) domain.RGB {
		i := plain.PixOffset(x, y)
		return domain.RGB{R: plain.Pix[i], G: plain.Pix[i+1], B: plain.Pix[i+2]}
	}

	outWidth, outHeight := reducedSize(width, height)
	pixels := make([]domain.RGB, outWidth*outHeight)
	for y := 0; y < outHeight; y++ {
		y0, y1 := boxRange(y, height, outHeight)
		for x := 0; x < outWidth; x++ {
			x0, x1 := boxRange(x, width, outWidth)
			pixels[y*outWidth+x] = boxAverage(at, x0, y0, x1, y1)
		}
	}
	return domain.PhotoImage{Width: outWidth, Height: outHeight, Pixels: pixels}
}

// reducedSize is the size an image of the given size is kept at: unchanged
// when its longest side already fits, otherwise scaled down in proportion
// with the longest side exactly maxSide.
func reducedSize(width, height int) (int, int) {
	longest := max(width, height)
	if longest <= maxSide {
		return width, height
	}
	if width >= height {
		return maxSide, max(1, rounded(height*maxSide, width))
	}
	return max(1, rounded(width*maxSide, height)), maxSide
}

// rounded is numerator/denominator rounded to the nearest integer.
func rounded(numerator, denominator int) int {
	return (numerator + denominator/2) / denominator
}

// boxRange is the half-open span of source pixels output pixel index covers
// along one side, always at least one pixel wide.
func boxRange(index, source, output int) (int, int) {
	start := index * source / output
	end := (index + 1) * source / output
	if end <= start {
		end = start + 1
	}
	return start, end
}

func boxAverage(at func(x, y int) domain.RGB, x0, y0, x1, y1 int) domain.RGB {
	var r, g, b, count int
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			pixel := at(x, y)
			r += int(pixel.R)
			g += int(pixel.G)
			b += int(pixel.B)
			count++
		}
	}
	half := count / 2
	return domain.RGB{
		R: uint8((r + half) / count),
		G: uint8((g + half) / count),
		B: uint8((b + half) / count),
	}
}

// orient applies an EXIF orientation (1-8) to the pixels, so the image is
// the way up the photographer saw it. An absent or unknown orientation
// leaves the image as stored.
func orient(img domain.PhotoImage, orientation int) domain.PhotoImage {
	if orientation < 2 || orientation > 8 {
		return img
	}

	width, height := img.Width, img.Height
	outWidth, outHeight := width, height
	if orientation >= 5 {
		outWidth, outHeight = height, width
	}

	pixels := make([]domain.RGB, outWidth*outHeight)
	for y := 0; y < outHeight; y++ {
		for x := 0; x < outWidth; x++ {
			var sx, sy int
			switch orientation {
			case 2: // mirrored left-right
				sx, sy = width-1-x, y
			case 3: // upside down
				sx, sy = width-1-x, height-1-y
			case 4: // mirrored top-bottom
				sx, sy = x, height-1-y
			case 5: // transposed across the main diagonal
				sx, sy = y, x
			case 6: // stored sideways; a quarter turn clockwise rights it
				sx, sy = y, height-1-x
			case 7: // transposed across the other diagonal
				sx, sy = width-1-y, height-1-x
			case 8: // stored sideways; a quarter turn counter-clockwise rights it
				sx, sy = width-1-y, x
			}
			pixels[y*outWidth+x] = img.Pixels[sy*width+sx]
		}
	}
	return domain.PhotoImage{Width: outWidth, Height: outHeight, Pixels: pixels}
}
