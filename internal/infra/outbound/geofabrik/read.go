package geofabrik

import (
	"context"
	"errors"
	"io"
	"os"
	"sync/atomic"
	"time"

	"github.com/qedus/osmpbf"

	"github.com/waliqueiroz/sobrevoo/internal/domain"
)

// checkEvery is how many objects of an extract are read between two looks
// at the context and the clock.
const checkEvery = 4096

// read filters the features of area out of the extract at path: every road
// and waterway and every body of water — a way or a multipolygon relation
// — with a node inside buffered (the area grown a little, so what leaves
// the area is drawn to its edge), and every named place inside area. An
// extract lists its nodes first, then its ways, then its relations, so one
// pass is enough: only the nodes inside buffered are kept, and a way or a
// relation is drawn with the nodes it has there, a way split where it
// leaves and comes back. report is called with how much of the file was
// read.
func (s Source) read(ctx context.Context, path string, area, buffered domain.BoundingBox, report func(domain.TransferProgress)) ([]domain.VectorFeature, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, downloadFailed("opening the OpenStreetMap extract", err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, downloadFailed("opening the OpenStreetMap extract", err)
	}

	counted := &countingReader{reader: file}
	decoder := osmpbf.NewDecoder(counted)
	decoder.SetBufferSize(osmpbf.MaxBlobSize)
	if err := decoder.Start(s.decoders); err != nil {
		return nil, unreadable(err)
	}

	start := time.Now()
	var last time.Time
	emit := func() {
		report(domain.TransferProgress{Done: counted.count(), Total: info.Size(), Elapsed: time.Since(start)})
	}

	collected := newCollector(area, buffered)
	for read := 1; ; read++ {
		object, err := decoder.Decode()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, unreadable(err)
		}
		collected.add(object)

		if read%checkEvery == 0 {
			if ctx.Err() != nil {
				return nil, interrupted(ctx.Err())
			}
			if now := time.Now(); now.Sub(last) >= s.progressInterval {
				last = now
				emit()
			}
		}
	}
	emit()
	return collected.features(), nil
}

func unreadable(cause error) error {
	return downloadFailed("reading the OpenStreetMap extract (delete it with \"sobrevoo cache clear --confirm\" to download it again)", cause)
}

// countingReader counts the bytes read through it, for the progress of a
// read that happens on the decoder's own goroutines.
type countingReader struct {
	reader io.Reader
	read   atomic.Int64
}

func (r *countingReader) Read(p []byte) (int, error) {
	n, err := r.reader.Read(p)
	r.read.Add(int64(n))
	return n, err
}

func (r *countingReader) count() int64 { return r.read.Load() }

// collector gathers, object by object, what the features of an area are
// made of.
type collector struct {
	area, buffered domain.BoundingBox

	// nodes is the position of every node inside buffered.
	nodes map[int64]domain.Coordinate

	// memberWays is the nodes of the ways a water relation may be made of
	// — ways with no tags or with water tags — that touch buffered.
	memberWays map[int64][]int64

	ways, relations, places []domain.VectorFeature
}

func newCollector(area, buffered domain.BoundingBox) *collector {
	return &collector{
		area:       area,
		buffered:   buffered,
		nodes:      map[int64]domain.Coordinate{},
		memberWays: map[int64][]int64{},
	}
}

func (c *collector) add(object any) {
	switch o := object.(type) {
	case *osmpbf.Node:
		c.addNode(o)
	case *osmpbf.Way:
		c.addWay(o)
	case *osmpbf.Relation:
		c.addRelation(o)
	}
}

func (c *collector) addNode(node *osmpbf.Node) {
	if !c.buffered.Contains(node.Lat, node.Lon) {
		return
	}
	position := domain.Coordinate{Latitude: node.Lat, Longitude: node.Lon}
	c.nodes[node.ID] = position
	place, isPlace := node.Tags["place"]
	name := node.Tags["name"]
	if isPlace && name != "" && c.area.Contains(node.Lat, node.Lon) {
		c.places = append(c.places, domain.VectorFeature{
			Kind:   domain.FeatureKindPlace,
			Class:  place,
			Name:   name,
			Points: []domain.Coordinate{position},
		})
	}
}

func (c *collector) addWay(way *osmpbf.Way) {
	kind, class, drawn := wayKind(way.Tags)
	member := len(way.Tags) == 0 || kind == domain.FeatureKindWater
	if !drawn && !member {
		return
	}
	runs := c.runs(way.NodeIDs)
	if len(runs) == 0 {
		return
	}
	if member {
		c.memberWays[way.ID] = append([]int64(nil), way.NodeIDs...)
	}
	if !drawn {
		return
	}
	complete := len(runs) == 1 && len(runs[0]) == len(way.NodeIDs)
	for _, points := range runs {
		c.ways = append(c.ways, domain.VectorFeature{
			Kind:   kind,
			Class:  class,
			Points: points,
			Closed: complete && len(points) > 3 && way.NodeIDs[0] == way.NodeIDs[len(way.NodeIDs)-1],
		})
	}
}

func (c *collector) addRelation(relation *osmpbf.Relation) {
	if relation.Tags["natural"] != "water" {
		return
	}
	var segments [][]domain.Coordinate
	for _, member := range relation.Members {
		if member.Type != osmpbf.WayType || (member.Role != "outer" && member.Role != "") {
			continue
		}
		nodes, ok := c.memberWays[member.ID]
		if !ok {
			continue
		}
		segments = append(segments, c.runs(nodes)...)
	}
	for _, ring := range outerRings(segments) {
		c.relations = append(c.relations, domain.VectorFeature{
			Kind:   domain.FeatureKindWater,
			Class:  "water",
			Points: ring,
			Closed: len(ring) > 3 && ring[0] == ring[len(ring)-1],
		})
	}
}

// runs is the stretches of consecutive nodes of a way whose positions are
// known — the parts of it inside buffered — each with two points or more.
func (c *collector) runs(ids []int64) [][]domain.Coordinate {
	var runs [][]domain.Coordinate
	var current []domain.Coordinate
	for _, id := range ids {
		position, ok := c.nodes[id]
		if !ok {
			if len(current) >= 2 {
				runs = append(runs, current)
			}
			current = nil
			continue
		}
		current = append(current, position)
	}
	if len(current) >= 2 {
		runs = append(runs, current)
	}
	return runs
}

// features is every feature gathered: the ways, the bodies of water mapped
// as relations, then the places, each in the order of the extract.
func (c *collector) features() []domain.VectorFeature {
	features := make([]domain.VectorFeature, 0, len(c.ways)+len(c.relations)+len(c.places))
	features = append(features, c.ways...)
	features = append(features, c.relations...)
	return append(features, c.places...)
}

// wayKind says what a way is, by its tags. A way that is both a road and a
// waterway (a ford) is drawn as the road.
func wayKind(tags map[string]string) (domain.FeatureKind, string, bool) {
	if class, ok := tags["highway"]; ok {
		return domain.FeatureKindRoad, class, true
	}
	if class, ok := tags["waterway"]; ok {
		return domain.FeatureKindWater, class, true
	}
	if tags["natural"] == "water" {
		return domain.FeatureKindWater, "water", true
	}
	return "", "", false
}
