package geofabrik

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/waliqueiroz/sobrevoo/internal/domain"
)

// region is one region of Geofabrik's index that has an extract: its id
// and name, the address of its .osm.pbf, and its outline, as polygons of
// rings of [longitude, latitude] points — the first ring of a polygon its
// outside, the others holes.
type region struct {
	ID       string
	Name     string
	Parent   string
	PBF      string
	Polygons [][][][2]float64
}

// label is the region as progress shows it.
func (r region) label() string {
	return fmt.Sprintf("%s (%s)", r.Name, r.ID)
}

// indexDocument is the part of Geofabrik's GeoJSON index a build reads.
type indexDocument struct {
	Features []struct {
		Properties struct {
			ID     string `json:"id"`
			Name   string `json:"name"`
			Parent string `json:"parent"`
			URLs   struct {
				PBF string `json:"pbf"`
			} `json:"urls"`
		} `json:"properties"`
		Geometry *struct {
			Type        string          `json:"type"`
			Coordinates json.RawMessage `json:"coordinates"`
		} `json:"geometry"`
	} `json:"features"`
}

// index is the regions of Geofabrik's index, from the cached copy while it
// is fresh, or downloaded again — when that fails and an old copy is
// there, the old copy serves: the outlines of regions hardly ever change.
func (s Source) index(ctx context.Context, progress func(domain.GeoDataBuildProgress)) ([]region, error) {
	path := filepath.Join(s.directory, indexFileName)
	info, statErr := os.Stat(path)
	fresh := statErr == nil && time.Since(info.ModTime()) < s.indexMaxAge
	if !fresh {
		// the index is small and has no published checksum, so it is always
		// downloaded whole, never resumed from a .part of unknown worth
		err := s.download(ctx, s.indexURL, path, "", false, func(transfer domain.TransferProgress) {
			progress(domain.GeoDataBuildProgress{Stage: domain.BuildStageFindingMapRegion, Detail: "downloading the region index", Transfer: transfer, HasTransfer: true})
		})
		if err != nil && (statErr != nil || ctx.Err() != nil) {
			return nil, err
		}
	}

	body, err := os.ReadFile(path)
	if err != nil {
		return nil, downloadFailed("reading the Geofabrik region index", err)
	}
	regions, err := decodeIndex(body)
	if err != nil {
		// a cached copy that no longer reads is dropped, so the next build
		// downloads it again
		_ = os.Remove(path)
		return nil, err
	}
	return regions, nil
}

// decodeIndex reads Geofabrik's index, keeping the regions that have an
// extract and an outline.
func decodeIndex(body []byte) ([]region, error) {
	var document indexDocument
	if err := json.Unmarshal(body, &document); err != nil {
		return nil, downloadFailed("reading the Geofabrik region index", err)
	}
	var regions []region
	for _, feature := range document.Features {
		properties := feature.Properties
		if properties.URLs.PBF == "" || feature.Geometry == nil {
			continue
		}
		polygons, err := decodePolygons(feature.Geometry.Type, feature.Geometry.Coordinates)
		if err != nil || len(polygons) == 0 {
			continue
		}
		regions = append(regions, region{
			ID:       properties.ID,
			Name:     properties.Name,
			Parent:   properties.Parent,
			PBF:      properties.URLs.PBF,
			Polygons: polygons,
		})
	}
	if len(regions) == 0 {
		return nil, fmt.Errorf("%w: the Geofabrik region index lists no region with an extract", domain.ErrGeoDataDownloadFailed)
	}
	return regions, nil
}

func decodePolygons(kind string, coordinates json.RawMessage) ([][][][2]float64, error) {
	switch kind {
	case "Polygon":
		var polygon [][][2]float64
		if err := json.Unmarshal(coordinates, &polygon); err != nil {
			return nil, err
		}
		return [][][][2]float64{polygon}, nil
	case "MultiPolygon":
		var polygons [][][][2]float64
		if err := json.Unmarshal(coordinates, &polygons); err != nil {
			return nil, err
		}
		return polygons, nil
	}
	return nil, fmt.Errorf("unsupported geometry %q", kind)
}

// smallestCover is the regions to read the area from: the set of regions
// of smallest total outline that together cover all of area, false when
// none does. A single region is the usual answer — the smallest whose
// outline covers the area —, but an area across the border of two regions
// is better read from both neighbors (the northeast and the southeast of
// Brazil, say) than from the whole country that holds them: the set of up
// to maxCoverRegions regions, among the smallest touching the area, that
// together cover a grid of points over it, wins when its outlines add up
// to less than the smallest single region's. A tie goes to the set with
// fewer regions, then to the lower ids, so the choice does not depend on
// the order of the index. The regions come in the order of their ids.
func smallestCover(regions []region, area domain.BoundingBox) ([]region, bool) {
	var best []region
	bestSize := math.Inf(1)
	consider := func(set []region) {
		size := 0.0
		for _, member := range set {
			size += member.size()
		}
		if best == nil || size < bestSize || (size == bestSize && betterTie(set, best)) {
			best, bestSize = append([]region(nil), set...), size
		}
	}

	edges := edgePoints(area, 8)
	for _, candidate := range regions {
		if candidate.covers(edges, area) {
			consider([]region{candidate})
		}
	}

	grid := gridPoints(area, 16)
	touching := touchingRegions(regions, grid)
	var choose func(start int, set []region)
	choose = func(start int, set []region) {
		if len(set) >= 2 && coveredTogether(set, grid) {
			consider(set)
			return
		}
		if len(set) == maxCoverRegions {
			return
		}
		for i := start; i < len(touching); i++ {
			choose(i+1, append(set, touching[i]))
		}
	}
	choose(0, nil)

	if best == nil {
		return nil, false
	}
	sort.Slice(best, func(i, j int) bool { return best[i].ID < best[j].ID })
	return best, true
}

// maxCoverRegions is the most regions an area is read from, and
// maxTouching how many of the smallest regions touching the area are
// tried in sets.
const (
	maxCoverRegions = 3
	maxTouching     = 12
)

// touchingRegions is the smallest regions with a point of grid inside
// them, smallest first.
func touchingRegions(regions []region, grid [][2]float64) []region {
	var touching []region
	for _, candidate := range regions {
		for _, point := range grid {
			if candidate.contains(point) {
				touching = append(touching, candidate)
				break
			}
		}
	}
	sort.Slice(touching, func(i, j int) bool {
		if a, b := touching[i].size(), touching[j].size(); a != b {
			return a < b
		}
		return touching[i].ID < touching[j].ID
	})
	if len(touching) > maxTouching {
		touching = touching[:maxTouching]
	}
	return touching
}

// coveredTogether says whether every point of grid is inside one of the
// regions of set.
func coveredTogether(set []region, grid [][2]float64) bool {
	for _, point := range grid {
		inside := false
		for _, member := range set {
			if member.contains(point) {
				inside = true
				break
			}
		}
		if !inside {
			return false
		}
	}
	return true
}

// betterTie says whether set wins a tie against other: fewer regions, then
// the lower ids.
func betterTie(set, other []region) bool {
	if len(set) != len(other) {
		return len(set) < len(other)
	}
	return idsOf(set) < idsOf(other)
}

func idsOf(set []region) string {
	ids := make([]string, len(set))
	for i, member := range set {
		ids[i] = member.ID
	}
	sort.Strings(ids)
	return strings.Join(ids, ",")
}

// gridPoints is a steps+1 by steps+1 grid of points over area, its edges
// included, as [longitude, latitude].
func gridPoints(area domain.BoundingBox, steps int) [][2]float64 {
	var points [][2]float64
	for i := 0; i <= steps; i++ {
		lat := area.MinLatitude + float64(i)/float64(steps)*(area.MaxLatitude-area.MinLatitude)
		for j := 0; j <= steps; j++ {
			lon := area.MinLongitude + float64(j)/float64(steps)*(area.MaxLongitude-area.MinLongitude)
			points = append(points, [2]float64{lon, lat})
		}
	}
	return points
}

// depth is how far below the top of the index a region is: 0 for a
// continent, 1 for a country, 2 for a region of a country.
func depth(chosen region, regions []region) int {
	parents := make(map[string]string, len(regions))
	for _, candidate := range regions {
		parents[candidate.ID] = candidate.Parent
	}
	level := 0
	for parent := chosen.Parent; parent != "" && level < 10; parent = parents[parent] {
		level++
	}
	return level
}

// edgePoints is the corners of area and steps-1 more points along each of
// its edges, as [longitude, latitude].
func edgePoints(area domain.BoundingBox, steps int) [][2]float64 {
	var points [][2]float64
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		lon := area.MinLongitude + t*(area.MaxLongitude-area.MinLongitude)
		lat := area.MinLatitude + t*(area.MaxLatitude-area.MinLatitude)
		points = append(points,
			[2]float64{lon, area.MinLatitude}, [2]float64{lon, area.MaxLatitude},
			[2]float64{area.MinLongitude, lat}, [2]float64{area.MaxLongitude, lat})
	}
	return points
}

func (r region) covers(points [][2]float64, area domain.BoundingBox) bool {
	for _, point := range points {
		if !r.contains(point) {
			return false
		}
	}
	for _, polygon := range r.Polygons {
		for _, ring := range polygon {
			for _, vertex := range ring {
				if vertex[1] > area.MinLatitude && vertex[1] < area.MaxLatitude &&
					vertex[0] > area.MinLongitude && vertex[0] < area.MaxLongitude {
					return false
				}
			}
		}
	}
	return true
}

// contains says whether point is inside one of the region's polygons and
// outside that polygon's holes.
func (r region) contains(point [2]float64) bool {
	for _, polygon := range r.Polygons {
		if len(polygon) == 0 || !ringContains(polygon[0], point) {
			continue
		}
		inHole := false
		for _, hole := range polygon[1:] {
			if ringContains(hole, point) {
				inHole = true
				break
			}
		}
		if !inHole {
			return true
		}
	}
	return false
}

// ringContains is the even-odd test of a point against a ring.
func ringContains(ring [][2]float64, point [2]float64) bool {
	inside := false
	for i, j := 0, len(ring)-1; i < len(ring); j, i = i, i+1 {
		a, b := ring[i], ring[j]
		if (a[1] > point[1]) != (b[1] > point[1]) {
			crossing := a[0] + (point[1]-a[1])*(b[0]-a[0])/(b[1]-a[1])
			if point[0] < crossing {
				inside = !inside
			}
		}
	}
	return inside
}

// size is the area of the region's outline in square degrees, holes taken
// out — only ever compared between regions.
func (r region) size() float64 {
	var total float64
	for _, polygon := range r.Polygons {
		for i, ring := range polygon {
			if i == 0 {
				total += ringArea(ring)
			} else {
				total -= ringArea(ring)
			}
		}
	}
	return total
}

func ringArea(ring [][2]float64) float64 {
	var sum float64
	for i, j := 0, len(ring)-1; i < len(ring); j, i = i, i+1 {
		sum += ring[j][0]*ring[i][1] - ring[i][0]*ring[j][1]
	}
	return math.Abs(sum) / 2
}
