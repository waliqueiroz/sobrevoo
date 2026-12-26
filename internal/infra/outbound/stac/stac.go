// Package stac reads the parts of a STAC search answer the scene catalogs
// of "geodata build" share — the Sentinel-2 catalog of Element 84
// (earthsearch) and the CBERS-4A catalog of INPE (inpe): the features of a
// page, the link to the next page, and the footprint geometry of a scene,
// judged the same way for both so coverage means the same thing whichever
// catalog offered the scene.
package stac

import (
	"encoding/json"

	"github.com/waliqueiroz/sobrevoo/internal/domain"
)

// SearchResponse is the part of a STAC search answer a build reads: the
// scenes of the page, and the link to the next page, if there is one.
type SearchResponse struct {
	Features []Feature `json:"features"`
	Links    []Link    `json:"links"`
}

// Link is a STAC link. The next page of a search is a POST to the same
// endpoint with the body the link gives, which repeats the search with a
// token for where the page ends.
type Link struct {
	Rel    string          `json:"rel"`
	Href   string          `json:"href"`
	Method string          `json:"method"`
	Body   json.RawMessage `json:"body"`
}

// Feature is one STAC item of a search answer: a scene, its footprint, its
// properties and its assets.
type Feature struct {
	ID         string           `json:"id"`
	BBox       []float64        `json:"bbox"`
	Geometry   *Geometry        `json:"geometry"`
	Properties Properties       `json:"properties"`
	Assets     map[string]Asset `json:"assets"`
}

// Properties is what a build reads of a feature's properties: when the
// scene was taken, and the cloud cover the catalog states — a pointer,
// because a catalog may state none at all (the INPE catalog states null
// for every CBERS-4A scene), which is not the same as zero.
type Properties struct {
	Datetime          string   `json:"datetime"`
	CloudCoverPercent *float64 `json:"eo:cloud_cover"`
}

// Asset is one file a feature offers, by address.
type Asset struct {
	Href string `json:"href"`
}

// Geometry is the GeoJSON footprint of a scene: a Polygon (a list of rings,
// the outer one first, then any holes) or a MultiPolygon (a list of
// polygons). The shape of Coordinates follows Type, so it is decoded in a
// second step, by OutlineOf.
type Geometry struct {
	Type        string          `json:"type"`
	Coordinates json.RawMessage `json:"coordinates"`
}

// OutlineOf is the footprint outline a GeoJSON geometry describes, or nil
// when the feature carries no geometry. A geometry of another shape, or
// with a position that is not a longitude and a latitude, is not usable.
func OutlineOf(g *Geometry) ([]domain.FootprintPolygon, bool) {
	if g == nil {
		return nil, true
	}

	var polygons [][][][]float64
	switch g.Type {
	case "Polygon":
		var rings [][][]float64
		if err := json.Unmarshal(g.Coordinates, &rings); err != nil {
			return nil, false
		}
		polygons = [][][][]float64{rings}
	case "MultiPolygon":
		if err := json.Unmarshal(g.Coordinates, &polygons); err != nil {
			return nil, false
		}
	default:
		return nil, false
	}

	var outline []domain.FootprintPolygon
	for _, rings := range polygons {
		if len(rings) == 0 {
			return nil, false
		}
		polygon := domain.FootprintPolygon{}
		for i, positions := range rings {
			ring, ok := ringOf(positions)
			if !ok {
				return nil, false
			}
			if i == 0 {
				polygon.Outer = ring
			} else {
				polygon.Holes = append(polygon.Holes, ring)
			}
		}
		outline = append(outline, polygon)
	}
	if len(outline) == 0 {
		return nil, false
	}
	return outline, true
}

// ringOf is one ring of a footprint: its positions, longitude first, as
// coordinates. A ring needs at least three positions to hold anything.
func ringOf(positions [][]float64) ([]domain.Coordinate, bool) {
	if len(positions) < 3 {
		return nil, false
	}
	ring := make([]domain.Coordinate, len(positions))
	for i, position := range positions {
		if len(position) < 2 {
			return nil, false
		}
		ring[i] = domain.Coordinate{Latitude: position[1], Longitude: position[0]}
	}
	return ring, true
}

// FootprintOf is the bounding box of a scene: the one the catalog states,
// or — when it states none — the box around the outline.
func FootprintOf(bbox []float64, outline []domain.FootprintPolygon) (domain.BoundingBox, bool) {
	if len(bbox) == 4 {
		return domain.BoundingBox{
			MinLongitude: bbox[0],
			MinLatitude:  bbox[1],
			MaxLongitude: bbox[2],
			MaxLatitude:  bbox[3],
		}, true
	}
	if len(bbox) != 0 || len(outline) == 0 {
		return domain.BoundingBox{}, false
	}

	footprint := domain.BoundingBox{
		MinLatitude:  outline[0].Outer[0].Latitude,
		MaxLatitude:  outline[0].Outer[0].Latitude,
		MinLongitude: outline[0].Outer[0].Longitude,
		MaxLongitude: outline[0].Outer[0].Longitude,
	}
	for _, polygon := range outline {
		for _, point := range polygon.Outer {
			footprint.MinLatitude = min(footprint.MinLatitude, point.Latitude)
			footprint.MaxLatitude = max(footprint.MaxLatitude, point.Latitude)
			footprint.MinLongitude = min(footprint.MinLongitude, point.Longitude)
			footprint.MaxLongitude = max(footprint.MaxLongitude, point.Longitude)
		}
	}
	return footprint, true
}
