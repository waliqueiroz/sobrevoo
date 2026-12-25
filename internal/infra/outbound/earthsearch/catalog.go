// Package earthsearch implements domain.SceneCatalog with the Earth Search
// STAC catalog of Element 84, which indexes the open Sentinel-2 L2A scenes
// whose true-colour imagery (the "visual" asset, a cloud optimized GeoTIFF)
// a build downloads. It is only ever called by "geodata build", the one
// command that reaches the network.
package earthsearch

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/waliqueiroz/sobrevoo/internal/domain"
)

// defaultEndpoint is the STAC search endpoint of Earth Search.
const defaultEndpoint = "https://earth-search.aws.element84.com/v1/search"

// collection is the STAC collection of Sentinel-2 level-2A scenes.
const collection = "sentinel-2-l2a"

// searchLimit is how many scenes one page of a search holds, and
// maxSearchPages how many pages are read: the search follows the
// catalog's next page until there is none, so the choice among the scenes
// is the domain's (SelectScenes), not the catalog's page size. A large
// area is a mosaic of a dozen or more Sentinel-2 tiles, each taken every
// few days for the twelve months searched, and every one of those tiles
// has to be in the answer for the mosaic to cover the area — a cut at one
// page, least cloudy first, could leave out a cloudier tile entirely. The
// page cap only bounds a catalog that never stops answering.
const (
	searchLimit    = 500
	maxSearchPages = 20
)

// Catalog finds Sentinel-2 scenes in Earth Search. The zero value is not
// usable; build one with NewCatalog.
type Catalog struct {
	endpoint string
	client   *http.Client

	// now is the clock the search window is measured from, a field so tests
	// can fix it.
	now func() time.Time

	// retryDelay is how long to wait before the one retry of a busy
	// catalog (429 or a 5xx answer), a field so tests do not wait.
	retryDelay time.Duration
}

// NewCatalog creates a Catalog talking to Earth Search.
func NewCatalog() Catalog {
	return Catalog{
		endpoint:   defaultEndpoint,
		client:     &http.Client{Timeout: 60 * time.Second},
		now:        time.Now,
		retryDelay: 5 * time.Second,
	}
}

// searchRequest is the STAC search body: the collection, the area, the last
// twelve months, the cloud limit, least cloudy first.
type searchRequest struct {
	Collections []string    `json:"collections"`
	BBox        [4]float64  `json:"bbox"`
	Datetime    string      `json:"datetime"`
	Query       searchQuery `json:"query"`
	SortBy      []sortField `json:"sortby"`
	Limit       int         `json:"limit"`
}

type searchQuery struct {
	CloudCover cloudCover `json:"eo:cloud_cover"`
}

type cloudCover struct {
	AtMost float64 `json:"lte"`
}

type sortField struct {
	Field     string `json:"field"`
	Direction string `json:"direction"`
}

// searchResponse is the part of the STAC answer a build reads: the scenes
// of the page, and the link to the next page, if there is one.
type searchResponse struct {
	Features []feature `json:"features"`
	Links    []link    `json:"links"`
}

// link is a STAC link. The next page of a search is a POST to the same
// endpoint with the body the link gives, which repeats the search with a
// token for where the page ends.
type link struct {
	Rel    string          `json:"rel"`
	Href   string          `json:"href"`
	Method string          `json:"method"`
	Body   json.RawMessage `json:"body"`
}

type feature struct {
	ID         string            `json:"id"`
	BBox       []float64         `json:"bbox"`
	Geometry   *geometry         `json:"geometry"`
	Properties featureProperties `json:"properties"`
	Assets     map[string]asset  `json:"assets"`
}

// geometry is the GeoJSON footprint of a scene: a Polygon (a list of
// rings, the outer one first, then any holes) or a MultiPolygon (a list
// of polygons). The shape of Coordinates follows Type, so it is decoded
// in a second step, by outlineOf.
type geometry struct {
	Type        string          `json:"type"`
	Coordinates json.RawMessage `json:"coordinates"`
}

type featureProperties struct {
	Datetime          string  `json:"datetime"`
	CloudCoverPercent float64 `json:"eo:cloud_cover"`
}

type asset struct {
	Href string `json:"href"`
}

// FindScenes searches Earth Search for the Sentinel-2 scenes of the last
// twelve months that intersect area with at most maxCloudPercent of cloud,
// least cloudy first. A scene without a visual asset, a footprint or a
// readable date is left out — it could not be built from anyway. Each scene
// carries its actual footprint outline, so coverage is judged on the
// rotated strip the imagery covers, not on its bounding box. A busy
// catalog (429, or a 5xx answer) is asked once more after a short wait,
// the same way the Overpass source retries. A catalog that cannot be
// reached or read is ErrGeoDataDownloadFailed; a stopped context is
// ErrGeoDataBuildInterrupted.
func (c Catalog) FindScenes(ctx context.Context, area domain.BoundingBox, maxCloudPercent float64) ([]domain.SatelliteScene, error) {
	now := c.now().UTC()
	body, err := json.Marshal(searchRequest{
		Collections: []string{collection},
		BBox:        [4]float64{area.MinLongitude, area.MinLatitude, area.MaxLongitude, area.MaxLatitude},
		Datetime:    now.AddDate(-1, 0, 0).Format(time.RFC3339) + "/" + now.Format(time.RFC3339),
		Query:       searchQuery{CloudCover: cloudCover{AtMost: maxCloudPercent}},
		SortBy:      []sortField{{Field: "properties.eo:cloud_cover", Direction: "asc"}},
		Limit:       searchLimit,
	})
	if err != nil {
		return nil, downloadFailed("building the scene search", err)
	}

	var scenes []domain.SatelliteScene
	for page := 0; page < maxSearchPages; page++ {
		answer, err := c.search(ctx, body)
		if err != nil {
			return nil, err
		}

		var found searchResponse
		if err := json.Unmarshal(answer, &found); err != nil {
			if ctx.Err() != nil {
				return nil, interrupted(ctx.Err())
			}
			return nil, downloadFailed("reading the scene search answer", err)
		}

		for _, candidate := range found.Features {
			scene, ok := sceneOf(candidate)
			if ok {
				scenes = append(scenes, scene)
			}
		}

		next, ok := c.nextPage(found.Links)
		if !ok || len(found.Features) == 0 {
			break
		}
		body = next
	}
	return scenes, nil
}

// nextPage is the body that asks for the page after this one, when the
// answer links one. Only a POST to this catalog's own endpoint is followed:
// an address an answer gives is never asked otherwise.
func (c Catalog) nextPage(links []link) ([]byte, bool) {
	for _, candidate := range links {
		if candidate.Rel != "next" {
			continue
		}
		if candidate.Href != c.endpoint || (candidate.Method != "" && candidate.Method != http.MethodPost) || len(candidate.Body) == 0 {
			return nil, false
		}
		return candidate.Body, true
	}
	return nil, false
}

// search asks the catalog, retrying once when it says it is busy: a 429, or
// a 5xx answer, after a short wait the context can cut short. Any other
// answer that is not a success fails at once — asking again would only get
// the same refusal.
func (c Catalog) search(ctx context.Context, body []byte) ([]byte, error) {
	answer, status, err := c.ask(ctx, body)
	if err == nil && (status == http.StatusTooManyRequests || status >= 500) {
		select {
		case <-ctx.Done():
			return nil, interrupted(ctx.Err())
		case <-time.After(c.retryDelay):
		}
		answer, status, err = c.ask(ctx, body)
	}
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		said := answer
		if len(said) > 512 {
			said = said[:512]
		}
		return nil, fmt.Errorf("%w: searching for a scene: Earth Search answered %d %s: %s",
			domain.ErrGeoDataDownloadFailed, status, http.StatusText(status), bytes.TrimSpace(said))
	}
	return answer, nil
}

// ask is one request to the catalog: the answer body and its status, or the
// error that kept it from being made or read.
func (c Catalog) ask(ctx context.Context, body []byte) ([]byte, int, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, 0, downloadFailed("building the scene search", err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", "sobrevoo/geodata-build")

	response, err := c.client.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return nil, 0, interrupted(ctx.Err())
		}
		return nil, 0, downloadFailed("searching for a scene", err)
	}
	defer response.Body.Close()

	answer, err := io.ReadAll(response.Body)
	if err != nil {
		if ctx.Err() != nil {
			return nil, 0, interrupted(ctx.Err())
		}
		return nil, 0, downloadFailed("reading the scene search answer", err)
	}
	return answer, response.StatusCode, nil
}

// sceneOf is the domain scene a STAC feature describes, when it describes
// one a build can use. The footprint is the geometry the catalog gives —
// the actual, rotated outline of the scene — with the bounding box as its
// pre-filter; a feature with a geometry that cannot be read is left out,
// because its coverage could not be judged, while one with no geometry at
// all is judged by its box.
func sceneOf(candidate feature) (domain.SatelliteScene, bool) {
	visual, ok := candidate.Assets["visual"]
	if !ok || visual.Href == "" {
		return domain.SatelliteScene{}, false
	}
	date, err := time.Parse(time.RFC3339, candidate.Properties.Datetime)
	if err != nil {
		return domain.SatelliteScene{}, false
	}

	outline, ok := outlineOf(candidate.Geometry)
	if !ok {
		return domain.SatelliteScene{}, false
	}
	footprint, ok := footprintOf(candidate.BBox, outline)
	if !ok {
		return domain.SatelliteScene{}, false
	}

	return domain.SatelliteScene{
		ID:                candidate.ID,
		Date:              date,
		CloudCoverPercent: candidate.Properties.CloudCoverPercent,
		ImageURL:          visual.Href,
		Footprint:         footprint,
		Outline:           outline,
	}, true
}

// outlineOf is the footprint outline a GeoJSON geometry describes, or nil
// when the feature carries no geometry. A geometry of another shape, or
// with a position that is not a longitude and a latitude, is not usable.
func outlineOf(g *geometry) ([]domain.FootprintPolygon, bool) {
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

// footprintOf is the bounding box of a scene: the one the catalog states,
// or — when it states none — the box around the outline.
func footprintOf(bbox []float64, outline []domain.FootprintPolygon) (domain.BoundingBox, bool) {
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

// downloadFailed wraps a step of the search that could not be done.
func downloadFailed(step string, cause error) error {
	return fmt.Errorf("%w: %s: %w", domain.ErrGeoDataDownloadFailed, step, cause)
}

// interrupted is the error of a build the user stopped.
func interrupted(cause error) error {
	return fmt.Errorf("%w: %w", domain.ErrGeoDataBuildInterrupted, cause)
}
