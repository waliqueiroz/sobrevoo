// Package overpass implements domain.VectorSource with the OpenStreetMap
// Overpass API: the roads, water and place names of an area, as data this
// tool renders itself — ready-made map tiles are never downloaded. Answers
// are kept in a disk cache keyed by the area, so rebuilding the same area
// does not ask Overpass again. It is only ever called by "geodata build",
// the one command that reaches the network.
package overpass

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/waliqueiroz/sobrevoo/internal/domain"
	"github.com/waliqueiroz/sobrevoo/internal/infra/outbound/atomicfile"
)

// defaultEndpoint is the public Overpass interpreter.
const defaultEndpoint = "https://overpass-api.de/api/interpreter"

// userAgent names this tool to Overpass, as its usage policy asks.
const userAgent = "sobrevoo/geodata-build"

// Source fetches map features from Overpass. The zero value is not usable;
// build one with NewSource.
type Source struct {
	endpoint string
	client   *http.Client

	// cacheDirectory holds the cached answers, one JSON file per area. It
	// is created when missing, and may be empty, which turns the cache off.
	cacheDirectory string

	// retryDelay is how long to wait before the one retry of a busy
	// Overpass (429 or 504), a field so tests do not wait.
	retryDelay time.Duration
}

// NewSource creates a Source talking to the public Overpass API and caching
// its answers in cacheDirectory.
func NewSource(cacheDirectory string) Source {
	return Source{
		endpoint:       defaultEndpoint,
		client:         &http.Client{Timeout: 240 * time.Second},
		cacheDirectory: cacheDirectory,
		retryDelay:     5 * time.Second,
	}
}

// answer is the part of an Overpass JSON answer a build reads. Remark is
// where Overpass reports a query that timed out or ran out of memory while
// still answering with partial data.
type answer struct {
	Remark   string    `json:"remark"`
	Elements []element `json:"elements"`
}

type element struct {
	Type      string            `json:"type"`
	Tags      map[string]string `json:"tags"`
	Latitude  float64           `json:"lat"`
	Longitude float64           `json:"lon"`
	Geometry  []geometryPoint   `json:"geometry"`
}

type geometryPoint struct {
	Latitude  float64 `json:"lat"`
	Longitude float64 `json:"lon"`
}

// Features returns the roads, water and named places of area, from the disk
// cache when this area was fetched before. A busy Overpass (429 or 504) is
// asked once more after a short wait. A source that cannot be reached or
// read is ErrGeoDataDownloadFailed; a stopped context is
// ErrGeoDataBuildInterrupted.
func (s Source) Features(ctx context.Context, area domain.BoundingBox) ([]domain.VectorFeature, error) {
	if cached, ok := s.readCache(area); ok {
		return featuresOf(cached), nil
	}

	body, err := s.fetch(ctx, area)
	if err != nil {
		return nil, err
	}
	decoded, err := decode(body)
	if err != nil {
		return nil, err
	}
	s.writeCache(area, body)
	return featuresOf(decoded), nil
}

// query is the Overpass QL for the features a build draws: every road,
// every waterway, every body of water, and every named place, with the
// geometry of the ways inline.
func query(area domain.BoundingBox) string {
	bbox := fmt.Sprintf("%.7f,%.7f,%.7f,%.7f",
		area.MinLatitude, area.MinLongitude, area.MaxLatitude, area.MaxLongitude)
	return "[out:json][timeout:120];(" +
		"way[highway](" + bbox + ");" +
		"way[waterway](" + bbox + ");" +
		"way[natural=water](" + bbox + ");" +
		"node[place](" + bbox + ");" +
		");out geom;"
}

// fetch asks Overpass for the area, retrying once when it says it is busy.
func (s Source) fetch(ctx context.Context, area domain.BoundingBox) ([]byte, error) {
	body, status, err := s.ask(ctx, area)
	if err == nil && (status == http.StatusTooManyRequests || status == http.StatusGatewayTimeout) {
		select {
		case <-ctx.Done():
			return nil, interrupted(ctx.Err())
		case <-time.After(s.retryDelay):
		}
		body, status, err = s.ask(ctx, area)
	}
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		said := body
		if len(said) > 512 {
			said = said[:512]
		}
		return nil, fmt.Errorf("%w: downloading map features: Overpass answered %d: %s",
			domain.ErrGeoDataDownloadFailed, status, strings.TrimSpace(string(said)))
	}
	return body, nil
}

// ask is one request to Overpass: the answer body and its status, or the
// error that kept it from being made or read.
func (s Source) ask(ctx context.Context, area domain.BoundingBox) ([]byte, int, error) {
	form := url.Values{"data": {query(area)}}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, s.endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, 0, downloadFailed("building the map features request", err)
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("User-Agent", userAgent)

	response, err := s.client.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return nil, 0, interrupted(ctx.Err())
		}
		return nil, 0, downloadFailed("downloading map features", err)
	}
	defer response.Body.Close()

	body, err := io.ReadAll(response.Body)
	if err != nil {
		if ctx.Err() != nil {
			return nil, 0, interrupted(ctx.Err())
		}
		return nil, 0, downloadFailed("reading the map features answer", err)
	}
	return body, response.StatusCode, nil
}

// decode reads an Overpass answer, refusing the partial data of a query
// Overpass itself reported as failed.
func decode(body []byte) (answer, error) {
	var decoded answer
	if err := json.Unmarshal(body, &decoded); err != nil {
		return answer{}, downloadFailed("reading the map features answer", err)
	}
	if strings.Contains(strings.ToLower(decoded.Remark), "error") {
		return answer{}, fmt.Errorf("%w: downloading map features: Overpass reported: %s",
			domain.ErrGeoDataDownloadFailed, decoded.Remark)
	}
	return decoded, nil
}

// featuresOf is the domain features of an answer: roads by their highway
// class, water by its waterway class (a body of water is class "water"),
// and named places as single points. A way without a usable geometry and a
// place without a name are left out — neither could be drawn.
func featuresOf(decoded answer) []domain.VectorFeature {
	var features []domain.VectorFeature
	for _, candidate := range decoded.Elements {
		switch candidate.Type {
		case "way":
			kind, class, ok := wayKind(candidate.Tags)
			points := pointsOf(candidate.Geometry)
			if !ok || len(points) < 2 {
				continue
			}
			features = append(features, domain.VectorFeature{
				Kind:   kind,
				Class:  class,
				Points: points,
				Closed: len(points) > 3 && points[0] == points[len(points)-1],
			})
		case "node":
			place, isPlace := candidate.Tags["place"]
			name := candidate.Tags["name"]
			if !isPlace || name == "" {
				continue
			}
			features = append(features, domain.VectorFeature{
				Kind:   domain.FeatureKindPlace,
				Class:  place,
				Name:   name,
				Points: []domain.Coordinate{{Latitude: candidate.Latitude, Longitude: candidate.Longitude}},
			})
		}
	}
	return features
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

func pointsOf(geometry []geometryPoint) []domain.Coordinate {
	points := make([]domain.Coordinate, len(geometry))
	for i, point := range geometry {
		points[i] = domain.Coordinate{Latitude: point.Latitude, Longitude: point.Longitude}
	}
	return points
}

// cachePath is where the answer for area is kept: a hash of the area
// rounded to four decimal places (about ten meters), so areas that differ
// only in their last digits share one answer.
func (s Source) cachePath(area domain.BoundingBox) string {
	key := fmt.Sprintf("%.4f,%.4f,%.4f,%.4f",
		area.MinLatitude, area.MinLongitude, area.MaxLatitude, area.MaxLongitude)
	sum := sha256.Sum256([]byte(key))
	return filepath.Join(s.cacheDirectory, "overpass-"+hex.EncodeToString(sum[:])+".json")
}

// readCache is the cached answer for area, when there is a readable one. A
// cache that cannot be read or decoded is simply a miss: the area is
// fetched again and the cache rewritten.
func (s Source) readCache(area domain.BoundingBox) (answer, bool) {
	if s.cacheDirectory == "" {
		return answer{}, false
	}
	body, err := os.ReadFile(s.cachePath(area))
	if err != nil {
		return answer{}, false
	}
	decoded, err := decode(body)
	if err != nil {
		return answer{}, false
	}
	return decoded, true
}

// writeCache keeps an answer for the next build of the same area. Failing
// to cache never fails the build: the features are already in hand.
func (s Source) writeCache(area domain.BoundingBox, body []byte) {
	if s.cacheDirectory == "" {
		return
	}
	if err := os.MkdirAll(s.cacheDirectory, 0o755); err != nil {
		return
	}
	_ = atomicfile.Publish(s.cachePath(area), true, func(w io.Writer) error {
		_, err := w.Write(body)
		return err
	})
}

// downloadFailed wraps a step of the download that could not be done.
func downloadFailed(step string, cause error) error {
	return fmt.Errorf("%w: %s: %w", domain.ErrGeoDataDownloadFailed, step, cause)
}

// interrupted is the error of a build the user stopped.
func interrupted(cause error) error {
	return fmt.Errorf("%w: %w", domain.ErrGeoDataBuildInterrupted, cause)
}
