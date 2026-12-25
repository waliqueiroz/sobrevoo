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

// read adds what the extract at path holds for the area to collected: the
// nodes inside its buffered area, every road and waterway and every body
// of water — a way or a multipolygon relation — touching it, and every
// named place inside the area. An extract lists its nodes first, then its
// ways, then its relations, so by the time a way comes its nodes are
// known. When the area takes several extracts, each is read into the same
// collector, which keeps each way, relation and place once, however many
// extracts hold it. report is called with how much of the file was read.
func (s Source) read(ctx context.Context, path string, collected *collector, report func(domain.TransferProgress)) error {
	file, err := os.Open(path)
	if err != nil {
		return downloadFailed("opening the OpenStreetMap extract", err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return downloadFailed("opening the OpenStreetMap extract", err)
	}

	counted := &countingReader{reader: file}
	decoder := osmpbf.NewDecoder(counted)
	decoder.SetBufferSize(osmpbf.MaxBlobSize)
	if err := decoder.Start(s.decoders); err != nil {
		return unreadable(err)
	}

	start := time.Now()
	var last time.Time
	emit := func() {
		report(domain.TransferProgress{Done: counted.count(), Total: info.Size(), Elapsed: time.Since(start)})
	}

	for read := 1; ; read++ {
		object, err := decoder.Decode()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return unreadable(err)
		}
		collected.add(object)

		if read%checkEvery == 0 {
			if ctx.Err() != nil {
				return interrupted(ctx.Err())
			}
			if now := time.Now(); now.Sub(last) >= s.progressInterval {
				last = now
				emit()
			}
		}
	}
	emit()
	return nil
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

// collector gathers, object by object and extract by extract, what the
// features of an area are made of, and builds them once every extract was
// read (features): only then are all the nodes of a way crossing from one
// extract into the next known.
type collector struct {
	area, buffered domain.BoundingBox

	// nodes is the position of every node inside buffered.
	nodes map[int64]domain.Coordinate

	// ways is every road, waterway and body of water touching buffered,
	// in the order first met; memberWays the nodes of the ways a water
	// relation may be made of — ways with no tags or with water tags.
	ways       []collectedWay
	seenWays   map[int64]bool
	memberWays map[int64][]int64

	relations     []collectedRelation
	seenRelations map[int64]bool

	places     []domain.VectorFeature
	seenPlaces map[int64]bool
}

type collectedWay struct {
	kind  domain.FeatureKind
	class string
	nodes []int64
}

type collectedRelation struct {
	outerWays []int64
}

func newCollector(area, buffered domain.BoundingBox) *collector {
	return &collector{
		area:          area,
		buffered:      buffered,
		nodes:         map[int64]domain.Coordinate{},
		seenWays:      map[int64]bool{},
		memberWays:    map[int64][]int64{},
		seenRelations: map[int64]bool{},
		seenPlaces:    map[int64]bool{},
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
	if isPlace && name != "" && c.area.Contains(node.Lat, node.Lon) && !c.seenPlaces[node.ID] {
		c.seenPlaces[node.ID] = true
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
	if (!drawn && !member) || !c.touches(way.NodeIDs) {
		return
	}
	nodes := append([]int64(nil), way.NodeIDs...)
	if member {
		c.memberWays[way.ID] = nodes
	}
	if drawn && !c.seenWays[way.ID] {
		c.seenWays[way.ID] = true
		c.ways = append(c.ways, collectedWay{kind: kind, class: class, nodes: nodes})
	}
}

func (c *collector) addRelation(relation *osmpbf.Relation) {
	if relation.Tags["natural"] != "water" || c.seenRelations[relation.ID] {
		return
	}
	var outer []int64
	touches := false
	for _, member := range relation.Members {
		if member.Type != osmpbf.WayType || (member.Role != "outer" && member.Role != "") {
			continue
		}
		outer = append(outer, member.ID)
		if _, ok := c.memberWays[member.ID]; ok {
			touches = true
		}
	}
	if !touches {
		return
	}
	c.seenRelations[relation.ID] = true
	c.relations = append(c.relations, collectedRelation{outerWays: outer})
}

// touches says whether any of the nodes is inside buffered.
func (c *collector) touches(ids []int64) bool {
	for _, id := range ids {
		if _, ok := c.nodes[id]; ok {
			return true
		}
	}
	return false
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
// as relations, then the places, each in the order first met. A way is
// drawn by its stretches inside buffered, split where it leaves and comes
// back; a relation by the outer rings stitched from its ways.
func (c *collector) features() []domain.VectorFeature {
	var features []domain.VectorFeature
	for _, way := range c.ways {
		runs := c.runs(way.nodes)
		complete := len(runs) == 1 && len(runs[0]) == len(way.nodes)
		for _, points := range runs {
			features = append(features, domain.VectorFeature{
				Kind:   way.kind,
				Class:  way.class,
				Points: points,
				Closed: complete && len(points) > 3 && way.nodes[0] == way.nodes[len(way.nodes)-1],
			})
		}
	}
	for _, relation := range c.relations {
		var segments [][]domain.Coordinate
		for _, id := range relation.outerWays {
			if nodes, ok := c.memberWays[id]; ok {
				segments = append(segments, c.runs(nodes)...)
			}
		}
		for _, ring := range outerRings(segments) {
			features = append(features, domain.VectorFeature{
				Kind:   domain.FeatureKindWater,
				Class:  "water",
				Points: ring,
				Closed: len(ring) > 3 && ring[0] == ring[len(ring)-1],
			})
		}
	}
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
