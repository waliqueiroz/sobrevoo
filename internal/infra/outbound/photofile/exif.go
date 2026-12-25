package photofile

import (
	"bytes"
	"encoding/binary"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/waliqueiroz/sobrevoo/internal/domain"
)

// exifData is what this adapter reads out of a photo's EXIF: the capture
// wall-clock time and its offset as recorded, the orientation, and the GPS
// position when a complete, valid one is recorded. Every field is optional;
// a malformed or out-of-bounds piece of EXIF simply leaves its field unset,
// never a panic and never a guessed value.
type exifData struct {
	dateTime    string // DateTimeOriginal, "2006:01:02 15:04:05"
	offset      string // OffsetTimeOriginal, "+HH:MM" or "-HH:MM"
	orientation int    // 1-8; 0 when absent or unknown
	latitude    float64
	longitude   float64
	hasPosition bool

	// gpsInstant is GPSDateStamp+GPSTimeStamp, which EXIF records in
	// UTC; hasGPSInstant says both were present and usable.
	gpsInstant    time.Time
	hasGPSInstant bool
}

// captureTime is the absolute instant the photo was taken, and where it
// came from — the source decides whether a camera-clock correction may
// move it (domain.PlacePhotos). The recorded wall-clock time in its
// recorded offset wins. Without a usable offset, the GPS date/time stamp
// — recorded in UTC, so it needs no offset and does not depend on the
// machine's time zone — wins over reading the wall-clock time as local
// time, which is the last resort. It reports false when none of the
// three is usable.
func (e exifData) captureTime() (time.Time, domain.PhotoTimeSource, bool) {
	if location, ok := parseOffset(e.offset); ok && e.dateTime != "" {
		if takenAt, err := time.ParseInLocation("2006:01:02 15:04:05", e.dateTime, location); err == nil {
			return takenAt, domain.PhotoTimeSourceOffset, true
		}
	}
	if e.hasGPSInstant {
		return e.gpsInstant, domain.PhotoTimeSourceGPS, true
	}
	if e.dateTime == "" {
		return time.Time{}, "", false
	}
	takenAt, err := time.ParseInLocation("2006:01:02 15:04:05", e.dateTime, time.Local)
	if err != nil {
		return time.Time{}, "", false
	}
	return takenAt, domain.PhotoTimeSourceLocal, true
}

// parseOffset reads an OffsetTimeOriginal ("+HH:MM" / "-HH:MM") as a fixed
// zone. Anything else is not an offset this adapter trusts.
func parseOffset(offset string) (*time.Location, bool) {
	if len(offset) != 6 || offset[3] != ':' || (offset[0] != '+' && offset[0] != '-') {
		return nil, false
	}
	hours, errHours := strconv.Atoi(offset[1:3])
	minutes, errMinutes := strconv.Atoi(offset[4:6])
	if errHours != nil || errMinutes != nil || hours > 23 || minutes > 59 {
		return nil, false
	}
	seconds := hours*3600 + minutes*60
	if offset[0] == '-' {
		seconds = -seconds
	}
	return time.FixedZone("", seconds), true
}

// jpegEXIF finds the EXIF APP1 segment of a JPEG and parses its TIFF block.
// It reports whether an EXIF segment was there at all.
func jpegEXIF(data []byte) (exifData, bool) {
	if len(data) < 4 || data[0] != 0xFF || data[1] != 0xD8 {
		return exifData{}, false
	}

	rest := data[2:]
	for len(rest) >= 2 {
		if rest[0] != 0xFF {
			return exifData{}, false
		}
		// A marker may be preceded by any number of 0xFF padding bytes.
		markerAt := 1
		for markerAt < len(rest) && rest[markerAt] == 0xFF {
			markerAt++
		}
		if markerAt >= len(rest) {
			return exifData{}, false
		}
		marker := rest[markerAt]
		rest = rest[markerAt+1:]

		switch {
		case marker == 0xD9 || marker == 0xDA:
			// End of image, or the compressed scan begins: EXIF, if any,
			// was before this.
			return exifData{}, false
		case marker == 0x01 || (marker >= 0xD0 && marker <= 0xD8):
			continue // standalone markers carry no segment
		}

		if len(rest) < 2 {
			return exifData{}, false
		}
		length := int(binary.BigEndian.Uint16(rest))
		if length < 2 || length > len(rest) {
			return exifData{}, false
		}
		payload := rest[2:length]
		rest = rest[length:]

		if marker == 0xE1 && bytes.HasPrefix(payload, []byte("Exif\x00\x00")) {
			return parseTIFF(payload[6:]), true
		}
	}
	return exifData{}, false
}

// pngEXIF finds the eXIf chunk of a PNG — whose content is a TIFF block
// directly, with no "Exif\0\0" prefix — and parses it. It reports whether
// such a chunk was there at all.
func pngEXIF(data []byte) (exifData, bool) {
	signature := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1A, '\n'}
	if !bytes.HasPrefix(data, signature) {
		return exifData{}, false
	}

	rest := data[len(signature):]
	for len(rest) >= 8 {
		length := uint64(binary.BigEndian.Uint32(rest))
		kind := string(rest[4:8])
		// A chunk is length, kind, content and a 4-byte CRC.
		if length+12 > uint64(len(rest)) {
			return exifData{}, false
		}
		content := rest[8 : 8+length]
		rest = rest[12+length:]

		switch kind {
		case "eXIf":
			return parseTIFF(content), true
		case "IEND":
			return exifData{}, false
		}
	}
	return exifData{}, false
}

// EXIF tags this adapter reads.
const (
	tagOrientation        = 0x0112
	tagExifIFD            = 0x8769
	tagGPSIFD             = 0x8825
	tagDateTimeOriginal   = 0x9003
	tagOffsetTimeOriginal = 0x9011
	tagGPSLatitudeRef     = 0x0001
	tagGPSLatitude        = 0x0002
	tagGPSLongitudeRef    = 0x0003
	tagGPSLongitude       = 0x0004
	tagGPSTimeStamp       = 0x0007
	tagGPSDateStamp       = 0x001D
)

// parseTIFF reads the fields this adapter needs from a TIFF block: IFD0 for
// the orientation and the pointers to the Exif and GPS IFDs, the Exif IFD
// for the capture time, and the GPS IFD for the position. Both byte orders
// are read. Anything malformed leaves the affected field unset.
func parseTIFF(data []byte) exifData {
	tiff, ok := newTIFFReader(data)
	if !ok {
		return exifData{}
	}

	var meta exifData
	ifd0, ok := tiff.ifd(tiff.firstIFD)
	if !ok {
		return exifData{}
	}

	if orientation, ok := tiff.short(ifd0, tagOrientation); ok && orientation >= 1 && orientation <= 8 {
		meta.orientation = orientation
	}
	// The capture time belongs in the Exif IFD, but some writers put it in
	// IFD0; reading it from either costs nothing.
	meta.dateTime, _ = tiff.ascii(ifd0, tagDateTimeOriginal)
	meta.offset, _ = tiff.ascii(ifd0, tagOffsetTimeOriginal)

	if pointer, ok := tiff.long(ifd0, tagExifIFD); ok {
		if exifIFD, ok := tiff.ifd(pointer); ok {
			if dateTime, ok := tiff.ascii(exifIFD, tagDateTimeOriginal); ok {
				meta.dateTime = dateTime
			}
			if offset, ok := tiff.ascii(exifIFD, tagOffsetTimeOriginal); ok {
				meta.offset = offset
			}
		}
	}

	if pointer, ok := tiff.long(ifd0, tagGPSIFD); ok {
		if gpsIFD, ok := tiff.ifd(pointer); ok {
			meta.latitude, meta.longitude, meta.hasPosition = tiff.position(gpsIFD)
			meta.gpsInstant, meta.hasGPSInstant = tiff.gpsInstant(gpsIFD)
		}
	}

	return meta
}

// position reads a complete GPS position from the GPS IFD: latitude and
// longitude as degrees/minutes/seconds rationals, signed by their reference
// (S and W negative). Anything missing or invalid is no position at all,
// never half of one.
func (t tiffReader) position(gpsIFD map[uint16]tiffEntry) (float64, float64, bool) {
	latitudeRef, okLatRef := t.ascii(gpsIFD, tagGPSLatitudeRef)
	longitudeRef, okLonRef := t.ascii(gpsIFD, tagGPSLongitudeRef)
	latitude, okLat := t.coordinate(gpsIFD, tagGPSLatitude, 90)
	longitude, okLon := t.coordinate(gpsIFD, tagGPSLongitude, 180)
	if !okLatRef || !okLonRef || !okLat || !okLon {
		return 0, 0, false
	}

	switch latitudeRef {
	case "N":
	case "S":
		latitude = -latitude
	default:
		return 0, 0, false
	}
	switch longitudeRef {
	case "E":
	case "W":
		longitude = -longitude
	default:
		return 0, 0, false
	}
	return latitude, longitude, true
}

// gpsInstant reads GPSDateStamp ("2006:01:02") and GPSTimeStamp (hour,
// minute and second rationals) as the UTC instant EXIF records them as.
// Anything missing or out of range is no instant at all, never a guessed
// one: a zeroed stamp some cameras write is not a capture time.
func (t tiffReader) gpsInstant(gpsIFD map[uint16]tiffEntry) (time.Time, bool) {
	date, ok := t.ascii(gpsIFD, tagGPSDateStamp)
	if !ok {
		return time.Time{}, false
	}
	day, err := time.Parse("2006:01:02", date)
	if err != nil {
		return time.Time{}, false
	}
	parts, ok := t.rationals(gpsIFD, tagGPSTimeStamp, 3)
	if !ok {
		return time.Time{}, false
	}
	hour, minute, second := parts[0], parts[1], parts[2]
	if hour >= 24 || minute >= 60 || second >= 60 {
		return time.Time{}, false
	}
	wholeSecond := math.Floor(second)
	instant := time.Date(day.Year(), day.Month(), day.Day(),
		int(hour), int(minute), int(wholeSecond),
		int(math.Round((second-wholeSecond)*float64(time.Second))), time.UTC)
	return instant, true
}

// coordinate reads one GPS coordinate — three rationals, degrees, minutes
// and seconds — as decimal degrees, no more than limit.
func (t tiffReader) coordinate(ifd map[uint16]tiffEntry, tag uint16, limit float64) (float64, bool) {
	parts, ok := t.rationals(ifd, tag, 3)
	if !ok {
		return 0, false
	}
	degrees, minutes, seconds := parts[0], parts[1], parts[2]
	if minutes >= 60 || seconds >= 60 {
		return 0, false
	}
	value := degrees + minutes/60 + seconds/3600
	if value > limit {
		return 0, false
	}
	return value, true
}

// tiffReader reads a TIFF block defensively: every offset and count is
// checked against the block before it is followed.
type tiffReader struct {
	data     []byte
	order    binary.ByteOrder
	firstIFD uint32
}

func newTIFFReader(data []byte) (tiffReader, bool) {
	if len(data) < 8 {
		return tiffReader{}, false
	}
	var order binary.ByteOrder
	switch string(data[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return tiffReader{}, false
	}
	if order.Uint16(data[2:4]) != 42 {
		return tiffReader{}, false
	}
	return tiffReader{data: data, order: order, firstIFD: order.Uint32(data[4:8])}, true
}

// tiffEntry is one IFD entry: a tag's type, value count, and the 4-byte
// field that holds the value itself or the offset of the value.
type tiffEntry struct {
	kind  uint16
	count uint32
	field []byte
}

// ifd reads the IFD at offset into its entries by tag. An IFD that does not
// fit in the block is not read at all.
func (t tiffReader) ifd(offset uint32) (map[uint16]tiffEntry, bool) {
	start := uint64(offset)
	if start+2 > uint64(len(t.data)) {
		return nil, false
	}
	count := uint64(t.order.Uint16(t.data[start:]))
	entriesAt := start + 2
	if entriesAt+count*12 > uint64(len(t.data)) {
		return nil, false
	}

	entries := make(map[uint16]tiffEntry, count)
	for i := uint64(0); i < count; i++ {
		at := entriesAt + i*12
		tag := t.order.Uint16(t.data[at:])
		entries[tag] = tiffEntry{
			kind:  t.order.Uint16(t.data[at+2:]),
			count: t.order.Uint32(t.data[at+4:]),
			field: t.data[at+8 : at+12],
		}
	}
	return entries, true
}

// typeSizes is the byte size of each TIFF field type, by type number.
var typeSizes = map[uint16]uint64{
	1:  1, // BYTE
	2:  1, // ASCII
	3:  2, // SHORT
	4:  4, // LONG
	5:  8, // RATIONAL
	6:  1, // SBYTE
	7:  1, // UNDEFINED
	8:  2, // SSHORT
	9:  4, // SLONG
	10: 8, // SRATIONAL
	11: 4, // FLOAT
	12: 8, // DOUBLE
}

// value is the raw bytes of an entry's value: inline in the entry when they
// fit, at the entry's offset otherwise. A value reaching outside the block
// is not read.
func (t tiffReader) value(entry tiffEntry) ([]byte, bool) {
	size, ok := typeSizes[entry.kind]
	if !ok {
		return nil, false
	}
	total := size * uint64(entry.count)
	if total <= 4 {
		return entry.field[:total], true
	}
	offset := uint64(t.order.Uint32(entry.field))
	if offset+total > uint64(len(t.data)) {
		return nil, false
	}
	return t.data[offset : offset+total], true
}

func (t tiffReader) ascii(ifd map[uint16]tiffEntry, tag uint16) (string, bool) {
	entry, ok := ifd[tag]
	if !ok || entry.kind != 2 {
		return "", false
	}
	raw, ok := t.value(entry)
	if !ok {
		return "", false
	}
	text := strings.TrimRight(string(raw), "\x00 ")
	if text == "" {
		return "", false
	}
	return text, true
}

func (t tiffReader) short(ifd map[uint16]tiffEntry, tag uint16) (int, bool) {
	entry, ok := ifd[tag]
	if !ok || entry.kind != 3 || entry.count < 1 {
		return 0, false
	}
	raw, ok := t.value(entry)
	if !ok || len(raw) < 2 {
		return 0, false
	}
	return int(t.order.Uint16(raw)), true
}

func (t tiffReader) long(ifd map[uint16]tiffEntry, tag uint16) (uint32, bool) {
	entry, ok := ifd[tag]
	if !ok || entry.kind != 4 || entry.count < 1 {
		return 0, false
	}
	raw, ok := t.value(entry)
	if !ok || len(raw) < 4 {
		return 0, false
	}
	return t.order.Uint32(raw), true
}

// rationals reads exactly count RATIONAL values as floats. A zero
// denominator is not a value.
func (t tiffReader) rationals(ifd map[uint16]tiffEntry, tag uint16, count int) ([]float64, bool) {
	entry, ok := ifd[tag]
	if !ok || entry.kind != 5 || entry.count != uint32(count) {
		return nil, false
	}
	raw, ok := t.value(entry)
	if !ok || len(raw) < count*8 {
		return nil, false
	}
	values := make([]float64, count)
	for i := range values {
		numerator := t.order.Uint32(raw[i*8:])
		denominator := t.order.Uint32(raw[i*8+4:])
		if denominator == 0 {
			return nil, false
		}
		values[i] = float64(numerator) / float64(denominator)
	}
	return values, true
}
