// Package inpe implements domain.SceneCatalog with the STAC catalog of
// INPE (Brazil's National Institute for Space Research), which indexes the
// open CBERS-4A/WPM fused scenes — 2 m true-colour imagery of the
// extent the archive declares, CC BY 4.0 — a build downloads when the user asks for
// --imagery cbers. It is only ever called by "geodata build", the one
// command that reaches the network.
//
// The catalog publishes no cloud cover for its scenes (eo:cloud_cover is
// null on every scene checked), and the published fused archive is sparse
// — over the real track that motivated stage 21 there were five scenes
// since 2023 — so the search looks at the whole archive instead of the
// last twelve months, and the cloud of each candidate is estimated from
// the thumbnail the catalog publishes for it.
package inpe

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/png"
	"io"
	"math"
	"net/http"
	"time"

	"github.com/waliqueiroz/sobrevoo/internal/domain"
	"github.com/waliqueiroz/sobrevoo/internal/infra/outbound/stac"
)

// defaultEndpoint is the STAC search endpoint of INPE's Brazil Data Cube.
const defaultEndpoint = "https://data.inpe.br/bdc/stac/v1/search"

// collection is the STAC collection of CBERS-4A/WPM fused scenes: the
// panchromatic 2 m band fused with the multispectral 8 m bands into one
// RGB cloud optimized GeoTIFF (the "tci" asset), with a PNG thumbnail.
const collection = "CB4A-WPM-PCA-FUSED-1"

// searchLimit is how many scenes one page of a search holds,
// maxSearchPages how many pages are read, and maxEstimatedScenes how many
// candidates get their cloud estimated from a thumbnail: the candidates
// come most recent first, and each thumbnail is some hundreds of
// kilobytes, so estimating without a cap would download without end as
// the archive grows. The cap is far above what one detail area has ever
// had — five scenes since 2023 over the track that motivated this stage.
const (
	searchLimit        = 100
	maxSearchPages     = 5
	maxEstimatedScenes = 24
)

// maxThumbnailBytes bounds a thumbnail download: the ones the catalog
// publishes are some hundreds of kilobytes, so only an answer that is not
// a thumbnail is refused by it.
const maxThumbnailBytes = 16 << 20

// thumbnailTimeout bounds one thumbnail download, well under the catalog
// client's timeout: a thumbnail is some hundreds of kilobytes, and a
// thumbnail host that hangs must not hold the build for the search's
// whole patience, candidate after candidate. maxThumbnailFailuresInARow
// is how many thumbnail failures in a row end the estimating: with no
// estimate yet, the catalog is treated as unavailable (the declared
// fallback's reason is then the true one, not "no scene within the cloud
// limit" when no cloud was estimated); with estimates already made, the
// scenes estimated so far — the most recent candidates — are what the
// search returns.
const (
	thumbnailTimeout           = 20 * time.Second
	maxThumbnailFailuresInARow = 3
)

// Catalog finds CBERS-4A scenes in the INPE catalog. The zero value is not
// usable; build one with NewCatalog.
type Catalog struct {
	endpoint string
	client   *http.Client

	// retryDelay is how long to wait before the one retry of a busy
	// catalog (429 or a 5xx answer), a field so tests do not wait.
	retryDelay time.Duration

	// thumbnailTimeout bounds one thumbnail download; zero means the
	// package default. A field so tests do not wait.
	thumbnailTimeout time.Duration
}

// NewCatalog creates a Catalog talking to the INPE STAC catalog. The
// timeout is longer than the Sentinel-2 catalog's: the INPE server is
// slow, and a search that gives up early would fall back to Sentinel-2
// for no reason.
func NewCatalog() Catalog {
	return Catalog{
		endpoint:         defaultEndpoint,
		client:           &http.Client{Timeout: 90 * time.Second},
		retryDelay:       5 * time.Second,
		thumbnailTimeout: thumbnailTimeout,
	}
}

// searchRequest is the STAC search body: the collection, the area, the
// most recent scenes first, and no date window — the archive is sparse,
// and an old clean scene may be the only usable one. There is no cloud
// query either: the catalog states no cloud cover to query by.
type searchRequest struct {
	Collections []string    `json:"collections"`
	BBox        [4]float64  `json:"bbox"`
	SortBy      []sortField `json:"sortby"`
	Limit       int         `json:"limit"`
}

type sortField struct {
	Field     string `json:"field"`
	Direction string `json:"direction"`
}

// FindScenes searches the INPE catalog for the CBERS-4A scenes intersecting
// area, most recent first, estimates the cloud of each candidate from its
// thumbnail over area, and returns the ones estimated at most
// maxCloudPercent. A scene without a tci asset, a footprint, a readable
// date or a usable thumbnail is left out — without an estimate there is no
// way to respect the cloud limit. Each scene carries its actual footprint
// outline, so coverage is judged on the strip the imagery covers, not on
// its bounding box. A busy catalog (429, or a 5xx answer) is asked once
// more after a short wait, the same way the Sentinel-2 catalog retries. A
// catalog that cannot be reached or read is ErrGeoDataDownloadFailed — the
// caller falls back to Sentinel-2, declared — and a stopped context is
// ErrGeoDataBuildInterrupted, which never falls back.
func (c Catalog) FindScenes(ctx context.Context, area domain.BoundingBox, maxCloudPercent float64) ([]domain.SatelliteScene, error) {
	body, err := json.Marshal(searchRequest{
		Collections: []string{collection},
		BBox:        [4]float64{area.MinLongitude, area.MinLatitude, area.MaxLongitude, area.MaxLatitude},
		SortBy:      []sortField{{Field: "properties.datetime", Direction: "desc"}},
		Limit:       searchLimit,
	})
	if err != nil {
		return nil, downloadFailed("building the CBERS-4A scene search", err)
	}

	var candidates []candidate
	for page := 0; page < maxSearchPages && len(candidates) < maxEstimatedScenes; page++ {
		answer, err := c.search(ctx, body)
		if err != nil {
			return nil, err
		}

		var found stac.SearchResponse
		if err := json.Unmarshal(answer, &found); err != nil {
			if ctx.Err() != nil {
				return nil, interrupted(ctx.Err())
			}
			return nil, downloadFailed("reading the CBERS-4A scene search answer", err)
		}

		for _, feature := range found.Features {
			if scene, thumbnail, ok := candidateOf(feature); ok {
				candidates = append(candidates, candidate{scene: scene, thumbnail: thumbnail})
			}
		}

		next, ok := c.nextPage(found.Links)
		if !ok || len(found.Features) == 0 {
			break
		}
		body = next
	}
	if len(candidates) > maxEstimatedScenes {
		candidates = candidates[:maxEstimatedScenes]
	}

	var scenes []domain.SatelliteScene
	estimated, failuresInARow := 0, 0
	var lastFailure error
	for _, candidate := range candidates {
		cloud, ok, err := c.estimateCloud(ctx, candidate, area)
		if err != nil {
			if errors.Is(err, domain.ErrGeoDataBuildInterrupted) || ctx.Err() != nil {
				return nil, err
			}
			// One bad thumbnail says nothing about the other scenes, so
			// it only leaves its candidate out — but failures are
			// counted, never silent: three in a row end the estimating,
			// and if none gave an estimate the search fails as a
			// download, so the fallback names the catalog, not a cloud
			// limit no estimate was ever compared to.
			failuresInARow++
			lastFailure = err
			if failuresInARow >= maxThumbnailFailuresInARow {
				if estimated == 0 {
					return nil, lastFailure
				}
				break
			}
			continue
		}
		if !ok {
			continue
		}
		failuresInARow = 0
		estimated++
		if cloud > maxCloudPercent {
			continue
		}
		candidate.scene.CloudCoverPercent = cloud
		scenes = append(scenes, candidate.scene)
	}
	if len(candidates) > 0 && estimated == 0 && lastFailure != nil {
		return nil, lastFailure
	}
	return scenes, nil
}

// candidate is a scene a build could use, with the address of the thumbnail
// its cloud is estimated from.
type candidate struct {
	scene     domain.SatelliteScene
	thumbnail string
}

// candidateOf is the candidate a STAC feature describes, when it describes
// one a build can use: a tci asset to read the imagery from, a thumbnail to
// estimate the cloud from, a readable date, and a footprint whose coverage
// can be judged — the geometry the catalog gives, with the bounding box as
// its pre-filter; a feature with a geometry that cannot be read is left
// out, while one with no geometry at all is judged by its box.
func candidateOf(feature stac.Feature) (domain.SatelliteScene, string, bool) {
	tci, ok := feature.Assets["tci"]
	if !ok || tci.Href == "" {
		return domain.SatelliteScene{}, "", false
	}
	thumbnail, ok := feature.Assets["thumbnail"]
	if !ok || thumbnail.Href == "" {
		return domain.SatelliteScene{}, "", false
	}
	date, err := time.Parse(time.RFC3339, feature.Properties.Datetime)
	if err != nil {
		return domain.SatelliteScene{}, "", false
	}

	outline, ok := stac.OutlineOf(feature.Geometry)
	if !ok {
		return domain.SatelliteScene{}, "", false
	}
	footprint, ok := stac.FootprintOf(feature.BBox, outline)
	if !ok {
		return domain.SatelliteScene{}, "", false
	}

	return domain.SatelliteScene{
		ID:                  feature.ID,
		Date:                date,
		Imagery:             domain.ImageryCBERS,
		CloudCoverEstimated: true,
		ImageURL:            tci.Href,
		Footprint:           footprint,
		Outline:             outline,
	}, thumbnail.Href, true
}

// The cloud estimate of a thumbnail window: a pixel counts as cloud when
// it is bright and barely saturated — cloud over the washed-out landscape
// of the raw fused product — and a near-black pixel is nodata, left out of
// the count entirely. On the real track that motivated this stage the
// estimate read about 0% for the clean scene of 2026-11-08 and about 5%
// for the one of 2026-10-08, which had cumulus over the town. It is an
// estimate, declared as one wherever the number is shown.
const (
	cloudBrightMinimum   = 200
	cloudSaturationRange = 40
	noDataMaximum        = 10
)

// estimateCloud downloads the thumbnail of candidate — under its own,
// shorter timeout — and estimates the cloud over area from the window of
// it the area falls in. A thumbnail that cannot be downloaded or decoded
// is an ErrGeoDataDownloadFailed the caller counts; ok is false, with no
// error, only when the thumbnail was read but its window over area holds
// no data pixel to estimate from. A stopped build context is interrupted,
// never a download failure; the thumbnail's own timeout running out is a
// download failure, never an interruption.
func (c Catalog) estimateCloud(ctx context.Context, candidate candidate, area domain.BoundingBox) (float64, bool, error) {
	timeout := c.thumbnailTimeout
	if timeout <= 0 {
		timeout = thumbnailTimeout
	}
	thumbnailCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	answer, status, err := c.ask(thumbnailCtx, http.MethodGet, candidate.thumbnail, nil)
	if err != nil {
		if ctx.Err() != nil {
			return 0, false, interrupted(ctx.Err())
		}
		if errors.Is(thumbnailCtx.Err(), context.DeadlineExceeded) {
			// The thumbnail's own timeout ran out while the build
			// itself was never stopped: a counted download failure,
			// not an interruption. The error from ask wraps the
			// interrupted sentinel — its context is the thumbnail's
			// — so it is not wrapped here, or errors.Is would call
			// this an interruption and the build would neither try
			// the next candidate nor fall back.
			return 0, false, downloadFailed(
				fmt.Sprintf("downloading the thumbnail of CBERS-4A scene %s", candidate.scene.ID),
				fmt.Errorf("no answer within %s", timeout))
		}
		return 0, false, downloadFailed(
			fmt.Sprintf("downloading the thumbnail of CBERS-4A scene %s", candidate.scene.ID), err)
	}
	if status != http.StatusOK {
		return 0, false, downloadFailed(
			fmt.Sprintf("downloading the thumbnail of CBERS-4A scene %s", candidate.scene.ID),
			fmt.Errorf("the catalog answered %d %s", status, http.StatusText(status)))
	}
	thumbnail, _, err := image.Decode(bytes.NewReader(answer))
	if err != nil {
		return 0, false, downloadFailed(
			fmt.Sprintf("reading the thumbnail of CBERS-4A scene %s", candidate.scene.ID), err)
	}
	cloud, ok := cloudEstimate(thumbnail, candidate.scene.Footprint, area)
	return cloud, ok, nil
}

// cloudEstimate is the estimated cloud percent of area in thumbnail, whose
// pixels span footprint: the window of the thumbnail the area falls in,
// counted by the bright-and-barely-saturated rule. It is not usable when
// the window holds no data pixel at all.
func cloudEstimate(thumbnail image.Image, footprint, area domain.BoundingBox) (float64, bool) {
	bounds := thumbnail.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if width == 0 || height == 0 ||
		!(footprint.MinLongitude < footprint.MaxLongitude) ||
		!(footprint.MinLatitude < footprint.MaxLatitude) {
		return 0, false
	}

	// The window of the thumbnail the area falls in, held to the image:
	// longitude and latitude map linearly onto the thumbnail, which is
	// close enough for an estimate over a detail area.
	column := func(longitude float64) int {
		fraction := (longitude - footprint.MinLongitude) / (footprint.MaxLongitude - footprint.MinLongitude)
		return min(width, max(0, int(math.Floor(fraction*float64(width)))))
	}
	row := func(latitude float64) int {
		fraction := (footprint.MaxLatitude - latitude) / (footprint.MaxLatitude - footprint.MinLatitude)
		return min(height, max(0, int(math.Floor(fraction*float64(height)))))
	}
	firstColumn, lastColumn := column(area.MinLongitude), column(area.MaxLongitude)
	firstRow, lastRow := row(area.MaxLatitude), row(area.MinLatitude)
	if lastColumn <= firstColumn {
		lastColumn = min(width, firstColumn+1)
	}
	if lastRow <= firstRow {
		lastRow = min(height, firstRow+1)
	}

	cloudy, counted := 0, 0
	for y := firstRow; y < lastRow; y++ {
		for x := firstColumn; x < lastColumn; x++ {
			red, green, blue, _ := thumbnail.At(bounds.Min.X+x, bounds.Min.Y+y).RGBA()
			r, g, b := int(red>>8), int(green>>8), int(blue>>8)
			brightest, darkest := max(r, g, b), min(r, g, b)
			if brightest <= noDataMaximum {
				continue
			}
			counted++
			if darkest > cloudBrightMinimum && brightest-darkest < cloudSaturationRange {
				cloudy++
			}
		}
	}
	if counted == 0 {
		return 0, false
	}
	return 100 * float64(cloudy) / float64(counted), true
}

// nextPage is the body that asks for the page after this one, when the
// answer links one. Only a POST to this catalog's own endpoint is followed:
// an address an answer gives is never asked otherwise.
func (c Catalog) nextPage(links []stac.Link) ([]byte, bool) {
	for _, link := range links {
		if link.Rel != "next" {
			continue
		}
		if link.Href != c.endpoint || (link.Method != "" && link.Method != http.MethodPost) || len(link.Body) == 0 {
			return nil, false
		}
		return link.Body, true
	}
	return nil, false
}

// search asks the catalog, retrying once when it says it is busy: a 429, or
// a 5xx answer, after a short wait the context can cut short. Any other
// answer that is not a success fails at once — asking again would only get
// the same refusal.
func (c Catalog) search(ctx context.Context, body []byte) ([]byte, error) {
	answer, status, err := c.ask(ctx, http.MethodPost, c.endpoint, body)
	if err == nil && (status == http.StatusTooManyRequests || status >= 500) {
		select {
		case <-ctx.Done():
			return nil, interrupted(ctx.Err())
		case <-time.After(c.retryDelay):
		}
		answer, status, err = c.ask(ctx, http.MethodPost, c.endpoint, body)
	}
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		said := answer
		if len(said) > 512 {
			said = said[:512]
		}
		return nil, fmt.Errorf("%w: searching for a CBERS-4A scene: the INPE catalog answered %d %s: %s",
			domain.ErrGeoDataDownloadFailed, status, http.StatusText(status), bytes.TrimSpace(said))
	}
	return answer, nil
}

// ask is one request: the answer body and its status, or the error that
// kept it from being made or read. A thumbnail answer is bounded, so an
// answer that is not a thumbnail cannot fill memory.
func (c Catalog) ask(ctx context.Context, method, address string, body []byte) ([]byte, int, error) {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	request, err := http.NewRequestWithContext(ctx, method, address, reader)
	if err != nil {
		return nil, 0, downloadFailed("building the CBERS-4A request", err)
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	request.Header.Set("Accept", "application/json, image/png")
	request.Header.Set("User-Agent", "sobrevoo/geodata-build")

	response, err := c.client.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return nil, 0, interrupted(ctx.Err())
		}
		return nil, 0, downloadFailed("asking the INPE catalog", err)
	}
	defer response.Body.Close()

	answer, err := io.ReadAll(io.LimitReader(response.Body, maxThumbnailBytes+1))
	if err != nil {
		if ctx.Err() != nil {
			return nil, 0, interrupted(ctx.Err())
		}
		return nil, 0, downloadFailed("reading the INPE catalog answer", err)
	}
	if len(answer) > maxThumbnailBytes {
		return nil, 0, downloadFailed("reading the INPE catalog answer",
			fmt.Errorf("the answer is larger than %d MiB, which is not a catalog answer or a thumbnail", maxThumbnailBytes>>20))
	}
	return answer, response.StatusCode, nil
}

// downloadFailed wraps a step of the search that could not be done.
func downloadFailed(step string, cause error) error {
	return fmt.Errorf("%w: %s: %w", domain.ErrGeoDataDownloadFailed, step, cause)
}

// interrupted is the error of a build the user stopped.
func interrupted(cause error) error {
	return fmt.Errorf("%w: %w", domain.ErrGeoDataBuildInterrupted, cause)
}
