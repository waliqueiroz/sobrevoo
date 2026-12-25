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

// searchLimit is how many scenes one search asks for, least cloudy first:
// far more than the one or two a build uses, so the choice among them is
// the domain's (SelectScenes), not the catalog's page size.
const searchLimit = 50

// Catalog finds Sentinel-2 scenes in Earth Search. The zero value is not
// usable; build one with NewCatalog.
type Catalog struct {
	endpoint string
	client   *http.Client

	// now is the clock the search window is measured from, a field so tests
	// can fix it.
	now func() time.Time
}

// NewCatalog creates a Catalog talking to Earth Search.
func NewCatalog() Catalog {
	return Catalog{
		endpoint: defaultEndpoint,
		client:   &http.Client{Timeout: 60 * time.Second},
		now:      time.Now,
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

// searchResponse is the part of the STAC answer a build reads.
type searchResponse struct {
	Features []feature `json:"features"`
}

type feature struct {
	ID         string            `json:"id"`
	BBox       []float64         `json:"bbox"`
	Properties featureProperties `json:"properties"`
	Assets     map[string]asset  `json:"assets"`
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
// readable date is left out — it could not be built from anyway. A catalog
// that cannot be reached or read is ErrGeoDataDownloadFailed; a stopped
// context is ErrGeoDataBuildInterrupted.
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

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, downloadFailed("building the scene search", err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", "sobrevoo/geodata-build")

	response, err := c.client.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return nil, interrupted(ctx.Err())
		}
		return nil, downloadFailed("searching for a scene", err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		said, _ := io.ReadAll(io.LimitReader(response.Body, 512))
		return nil, fmt.Errorf("%w: searching for a scene: Earth Search answered %s: %s",
			domain.ErrGeoDataDownloadFailed, response.Status, bytes.TrimSpace(said))
	}

	var found searchResponse
	if err := json.NewDecoder(response.Body).Decode(&found); err != nil {
		if ctx.Err() != nil {
			return nil, interrupted(ctx.Err())
		}
		return nil, downloadFailed("reading the scene search answer", err)
	}

	var scenes []domain.SatelliteScene
	for _, candidate := range found.Features {
		scene, ok := sceneOf(candidate)
		if ok {
			scenes = append(scenes, scene)
		}
	}
	return scenes, nil
}

// sceneOf is the domain scene a STAC feature describes, when it describes
// one a build can use.
func sceneOf(candidate feature) (domain.SatelliteScene, bool) {
	visual, ok := candidate.Assets["visual"]
	if !ok || visual.Href == "" || len(candidate.BBox) != 4 {
		return domain.SatelliteScene{}, false
	}
	date, err := time.Parse(time.RFC3339, candidate.Properties.Datetime)
	if err != nil {
		return domain.SatelliteScene{}, false
	}
	return domain.SatelliteScene{
		ID:                candidate.ID,
		Date:              date,
		CloudCoverPercent: candidate.Properties.CloudCoverPercent,
		ImageURL:          visual.Href,
		Footprint: domain.BoundingBox{
			MinLongitude: candidate.BBox[0],
			MinLatitude:  candidate.BBox[1],
			MaxLongitude: candidate.BBox[2],
			MaxLatitude:  candidate.BBox[3],
		},
	}, true
}

// downloadFailed wraps a step of the search that could not be done.
func downloadFailed(step string, cause error) error {
	return fmt.Errorf("%w: %s: %w", domain.ErrGeoDataDownloadFailed, step, cause)
}

// interrupted is the error of a build the user stopped.
func interrupted(cause error) error {
	return fmt.Errorf("%w: %w", domain.ErrGeoDataBuildInterrupted, cause)
}
