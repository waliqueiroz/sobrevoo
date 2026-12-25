package geofabrik

import "github.com/waliqueiroz/sobrevoo/internal/domain"

// outerRings assembles the outer rings of a water relation from the
// stretches of its outer ways. One ring is often split over several ways,
// in no promised order or direction, so the segments are stitched end to
// end — segments of one ring share their end nodes, and so their
// coordinates, exactly. A ring that does not close (part of it is outside
// the area kept, or the data is incomplete) is returned as it stands, to
// be drawn as a line instead of a filled body. Inner rings (islands) are
// not cut out — the feature model has no holes.
func outerRings(segments [][]domain.Coordinate) [][]domain.Coordinate {
	segments = append([][]domain.Coordinate(nil), segments...)
	var rings [][]domain.Coordinate
	for len(segments) > 0 {
		ring := segments[0]
		segments = segments[1:]
		for ring[0] != ring[len(ring)-1] {
			joined := false
			for i, segment := range segments {
				extended, ok := extend(ring, segment)
				if !ok {
					continue
				}
				ring = extended
				segments = append(segments[:i], segments[i+1:]...)
				joined = true
				break
			}
			if !joined {
				break
			}
		}
		rings = append(rings, ring)
	}
	return rings
}

// extend joins segment onto either end of ring, turning it around when it
// runs the other way, and says whether it joined at all. The shared end
// point is kept once.
func extend(ring, segment []domain.Coordinate) ([]domain.Coordinate, bool) {
	first, last := ring[0], ring[len(ring)-1]
	switch {
	case segment[0] == last:
		return append(ring, segment[1:]...), true
	case segment[len(segment)-1] == last:
		return append(ring, reversed(segment[:len(segment)-1])...), true
	case segment[len(segment)-1] == first:
		return append(append([]domain.Coordinate(nil), segment[:len(segment)-1]...), ring...), true
	case segment[0] == first:
		return append(reversed(segment[1:]), ring...), true
	}
	return ring, false
}

func reversed(points []domain.Coordinate) []domain.Coordinate {
	turned := make([]domain.Coordinate, len(points))
	for i, point := range points {
		turned[len(points)-1-i] = point
	}
	return turned
}
