package geofabrik

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/waliqueiroz/sobrevoo/internal/domain"
)

var testArea = domain.BoundingBox{
	MinLatitude: -13.51, MaxLatitude: -13.385,
	MinLongitude: -39.995, MaxLongitude: -39.878,
}

func coordinate(lat, lon float64) domain.Coordinate {
	return domain.Coordinate{Latitude: lat, Longitude: lon}
}

// rounded is features with their coordinates rounded to the seven decimal
// places an extract stores them with, so they compare with the ones
// written in the test.
func rounded(features []domain.VectorFeature) []domain.VectorFeature {
	round := func(v float64) float64 { return math.Round(v*1e7) / 1e7 }
	out := make([]domain.VectorFeature, len(features))
	for i, feature := range features {
		out[i] = feature
		out[i].Points = make([]domain.Coordinate, len(feature.Points))
		for j, point := range feature.Points {
			out[i].Points[j] = coordinate(round(point.Latitude), round(point.Longitude))
		}
	}
	return out
}

// testExtract is an extract of the area: a road, a river and a lake inside
// it, a building (not drawn), roads that leave the area and come back, a
// lake mapped as a relation of two untagged ways, and places inside and
// outside the area.
func testExtract(t *testing.T) []byte {
	t.Helper()
	nodes := []fixtureNode{
		{ID: 1, Lat: -13.45, Lon: -39.99}, {ID: 2, Lat: -13.44, Lon: -39.90},
		{ID: 3, Lat: -13.50, Lon: -39.95}, {ID: 4, Lat: -13.40, Lon: -39.94},
		{ID: 5, Lat: -13.48, Lon: -39.96}, {ID: 6, Lat: -13.48, Lon: -39.95}, {ID: 7, Lat: -13.47, Lon: -39.95},
		{ID: 20, Lat: -13.445, Lon: -39.939, Tags: map[string]string{"place": "village", "name": "Itaquara"}},
		{ID: 21, Lat: -13.44, Lon: -39.93, Tags: map[string]string{"place": "hamlet"}},
		{ID: 22, Lat: -13.38, Lon: -39.90, Tags: map[string]string{"place": "town", "name": "Fora"}},
		{ID: 30, Lat: -12.0, Lon: -38.0}, {ID: 31, Lat: -12.1, Lon: -38.1},
		{ID: 33, Lat: -13.46, Lon: -39.98}, {ID: 34, Lat: -13.46, Lon: -39.97},
		{ID: 35, Lat: -13.46, Lon: -39.92}, {ID: 36, Lat: -13.46, Lon: -39.91},
		{ID: 41, Lat: -13.42, Lon: -39.93}, {ID: 42, Lat: -13.42, Lon: -39.92},
		{ID: 43, Lat: -13.41, Lon: -39.92}, {ID: 44, Lat: -13.41, Lon: -39.93},
		{ID: 50, Lat: -12.2, Lon: -38.2},
	}
	ways := []fixtureWay{
		{ID: 10, Nodes: []int64{1, 2}, Tags: map[string]string{"highway": "primary", "name": "BA-250"}},
		{ID: 11, Nodes: []int64{3, 4}, Tags: map[string]string{"waterway": "river"}},
		{ID: 12, Nodes: []int64{5, 6, 7, 5}, Tags: map[string]string{"natural": "water"}},
		{ID: 13, Nodes: []int64{1, 2}, Tags: map[string]string{"building": "yes"}},
		{ID: 14, Nodes: []int64{30, 1, 2, 31}, Tags: map[string]string{"highway": "secondary"}},
		{ID: 15, Nodes: []int64{33, 34, 30, 35, 36}, Tags: map[string]string{"highway": "track"}},
		{ID: 16, Nodes: []int64{41, 42, 43}},
		{ID: 17, Nodes: []int64{43, 44, 41}},
		{ID: 18, Nodes: []int64{30, 50}, Tags: map[string]string{"highway": "trunk"}},
	}
	relations := []fixtureRelation{
		{ID: 40, Members: []fixtureMember{{WayID: 17, Role: "outer"}, {WayID: 16, Role: "outer"}},
			Tags: map[string]string{"type": "multipolygon", "natural": "water"}},
	}
	return extractBytes(t, nodes, ways, relations)
}

// wantFeatures is what testExtract holds for testArea.
var wantFeatures = []domain.VectorFeature{
	{Kind: domain.FeatureKindRoad, Class: "primary", Points: []domain.Coordinate{coordinate(-13.45, -39.99), coordinate(-13.44, -39.90)}},
	{Kind: domain.FeatureKindWater, Class: "river", Points: []domain.Coordinate{coordinate(-13.50, -39.95), coordinate(-13.40, -39.94)}},
	{Kind: domain.FeatureKindWater, Class: "water", Closed: true, Points: []domain.Coordinate{
		coordinate(-13.48, -39.96), coordinate(-13.48, -39.95), coordinate(-13.47, -39.95), coordinate(-13.48, -39.96)}},
	{Kind: domain.FeatureKindRoad, Class: "secondary", Points: []domain.Coordinate{coordinate(-13.45, -39.99), coordinate(-13.44, -39.90)}},
	{Kind: domain.FeatureKindRoad, Class: "track", Points: []domain.Coordinate{coordinate(-13.46, -39.98), coordinate(-13.46, -39.97)}},
	{Kind: domain.FeatureKindRoad, Class: "track", Points: []domain.Coordinate{coordinate(-13.46, -39.92), coordinate(-13.46, -39.91)}},
	{Kind: domain.FeatureKindWater, Class: "water", Closed: true, Points: []domain.Coordinate{
		coordinate(-13.41, -39.92), coordinate(-13.41, -39.93), coordinate(-13.42, -39.93), coordinate(-13.42, -39.92), coordinate(-13.41, -39.92)}},
	{Kind: domain.FeatureKindPlace, Class: "village", Name: "Itaquara", Points: []domain.Coordinate{coordinate(-13.445, -39.939)}},
}

// rectangle is a GeoJSON polygon ring, as [longitude, latitude].
func rectangle(minLon, minLat, maxLon, maxLat float64) string {
	return fmt.Sprintf("[[[%g,%g],[%g,%g],[%g,%g],[%g,%g],[%g,%g]]]",
		minLon, minLat, maxLon, minLat, maxLon, maxLat, minLon, maxLat, minLon, minLat)
}

// geofabrikServer serves an index with four regions — Brazil, its
// northeast (the smallest covering the test area), its southeast (beside
// the northeast, overlapping it a little) and its south (covering neither)
// — and the extract of the northeast, with its checksum, and
// counts what was asked of it.
type geofabrikServer struct {
	*httptest.Server
	extract  []byte
	checksum string

	mu       sync.Mutex
	requests map[string]int
	ranges   []string

	// failExtract makes the extract answer 503.
	failExtract bool

	// stallExtract makes the extract send its first half and then nothing
	// more until the client gives up.
	stallExtract bool

	// staleChecksums are checksums answered, one per request, before the
	// right one: what the server published before a newer extract.
	staleChecksums []string

	// others are the extracts of the other regions, by id, served with
	// their right checksums.
	others map[string][]byte
}

func newGeofabrikServer(t *testing.T, extract []byte) *geofabrikServer {
	t.Helper()
	sum := md5.Sum(extract)
	server := &geofabrikServer{extract: extract, checksum: hex.EncodeToString(sum[:]), requests: map[string]int{}, others: map[string][]byte{}}
	server.Server = httptest.NewServer(http.HandlerFunc(server.serve))
	t.Cleanup(server.Close)
	return server
}

func (s *geofabrikServer) index() string {
	region := func(id, name, parent, geometry string) string {
		return fmt.Sprintf(`{"type":"Feature","properties":{"id":%q,"name":%q,"parent":%q,"urls":{"pbf":%q}},
			"geometry":{"type":"MultiPolygon","coordinates":[%s]}}`, id, name, parent, s.URL+"/"+id+"-latest.osm.pbf", geometry)
	}
	return `{"type":"FeatureCollection","features":[` +
		region("brazil", "Brazil", "south-america", rectangle(-75, -35, -30, 6)) + "," +
		region("nordeste", "Nordeste", "brazil", rectangle(-49, -14, -34, -1)) + "," +
		region("sudeste", "Sudeste", "brazil", rectangle(-53, -25, -39, -13.9)) + "," +
		region("sul", "Sul", "brazil", rectangle(-58, -34, -47, -22)) + "," +
		`{"type":"Feature","properties":{"id":"antarctica","name":"Antarctica","urls":{}},"geometry":null}` +
		`]}`
}

func (s *geofabrikServer) serve(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.requests[r.URL.Path]++
	if rangeHeader := r.Header.Get("Range"); rangeHeader != "" {
		s.ranges = append(s.ranges, rangeHeader)
	}
	fail, stall := s.failExtract, s.stallExtract
	checksum := s.checksum
	if r.URL.Path == "/nordeste-latest.osm.pbf.md5" && len(s.staleChecksums) > 0 {
		checksum, s.staleChecksums = s.staleChecksums[0], s.staleChecksums[1:]
	}
	other, isOther := s.others[strings.TrimSuffix(strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/"), ".md5"), "-latest.osm.pbf")]
	s.mu.Unlock()

	if isOther {
		if strings.HasSuffix(r.URL.Path, ".md5") {
			sum := md5.Sum(other)
			fmt.Fprintf(w, "%s  extract\n", hex.EncodeToString(sum[:]))
			return
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(other)))
		if r.Method != http.MethodHead {
			_, _ = w.Write(other)
		}
		return
	}

	switch r.URL.Path {
	case "/index-v1.json":
		_, _ = w.Write([]byte(s.index()))
	case "/nordeste-latest.osm.pbf.md5":
		fmt.Fprintf(w, "%s  nordeste-latest.osm.pbf\n", checksum)
	case "/nordeste-latest.osm.pbf":
		if fail {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		body := s.extract
		if stall {
			w.Header().Set("Content-Length", strconv.Itoa(len(body)))
			_, _ = w.Write(body[:len(body)/2])
			w.(http.Flusher).Flush()
			<-r.Context().Done()
			return
		}
		if rangeHeader := r.Header.Get("Range"); strings.HasPrefix(rangeHeader, "bytes=") {
			from, err := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(rangeHeader, "bytes="), "-"))
			if err != nil || from > len(body) {
				w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
				return
			}
			w.Header().Set("Content-Length", strconv.Itoa(len(body)-from))
			w.WriteHeader(http.StatusPartialContent)
			_, _ = w.Write(body[from:])
			return
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		_, _ = w.Write(body)
	default:
		http.NotFound(w, r)
	}
}

func (s *geofabrikServer) asked(path string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.requests[path]
}

// sourceFor is a Source talking to server, caching under a new temporary
// directory, reporting every bit of progress.
func sourceFor(t *testing.T, server *geofabrikServer) Source {
	t.Helper()
	source := NewSource(t.TempDir())
	source.indexURL = server.URL + "/index-v1.json"
	source.progressInterval = 0
	source.decoders = 2
	return source
}

func Test_Source_Features(t *testing.T) {
	t.Run("should pick the smallest region covering the area, download its extract and filter the area's features out of it", func(t *testing.T) {
		// given
		server := newGeofabrikServer(t, testExtract(t))
		source := sourceFor(t, server)

		// when
		features, err := source.Features(context.Background(), testArea, nil)

		// then
		require.NoError(t, err)
		assert.Equal(t, wantFeatures, rounded(features))
		assert.Equal(t, 1, server.asked("/nordeste-latest.osm.pbf"))
		assert.Zero(t, server.asked("/brazil-latest.osm.pbf"))
		assert.FileExists(t, filepath.Join(source.directory, "nordeste.osm.pbf"))
		assert.NoFileExists(t, filepath.Join(source.directory, "nordeste.osm.pbf.part"))
	})

	t.Run("should reuse the cached index and extract on the next build", func(t *testing.T) {
		// given
		server := newGeofabrikServer(t, testExtract(t))
		source := sourceFor(t, server)
		_, err := source.Features(context.Background(), testArea, nil)
		require.NoError(t, err)

		// when
		features, err := source.Features(context.Background(), testArea, nil)

		// then
		require.NoError(t, err)
		assert.Equal(t, wantFeatures, rounded(features))
		assert.Equal(t, 1, server.asked("/index-v1.json"))
		assert.Equal(t, 1, server.asked("/nordeste-latest.osm.pbf"))
	})

	t.Run("should report each step, and how far the download and the reading got", func(t *testing.T) {
		// given
		extract := testExtract(t)
		server := newGeofabrikServer(t, extract)
		source := sourceFor(t, server)
		var reports []domain.GeoDataBuildProgress

		// when
		_, err := source.Features(context.Background(), testArea, func(progress domain.GeoDataBuildProgress) {
			reports = append(reports, progress)
		})

		// then
		require.NoError(t, err)
		require.NotEmpty(t, reports)
		assert.Equal(t, domain.GeoDataBuildProgress{Stage: domain.BuildStageFindingMapRegion}, reports[0])
		assert.Contains(t, reports, domain.GeoDataBuildProgress{Stage: domain.BuildStageFindingMapRegion, Detail: "Nordeste (nordeste)"})

		var lastDownload, lastRead domain.GeoDataBuildProgress
		for _, report := range reports {
			switch report.Stage {
			case domain.BuildStageDownloadingMapExtract:
				lastDownload = report
			case domain.BuildStageReadingMapExtract:
				lastRead = report
			}
		}
		assert.True(t, lastDownload.HasTransfer)
		assert.Equal(t, "Nordeste", lastDownload.Detail)
		assert.Equal(t, int64(len(extract)), lastDownload.Transfer.Done)
		assert.Equal(t, int64(len(extract)), lastDownload.Transfer.Total)
		assert.True(t, lastRead.HasTransfer)
		assert.Equal(t, "Nordeste", lastRead.Detail)
		assert.Equal(t, int64(len(extract)), lastRead.Transfer.Total)
		assert.Equal(t, int64(len(extract)), lastRead.Transfer.Done)
	})

	t.Run("should say the extract was cached when it reads a cached one", func(t *testing.T) {
		// given
		server := newGeofabrikServer(t, testExtract(t))
		source := sourceFor(t, server)
		_, err := source.Features(context.Background(), testArea, nil)
		require.NoError(t, err)
		var details []string

		// when
		_, err = source.Features(context.Background(), testArea, func(progress domain.GeoDataBuildProgress) {
			if progress.Stage == domain.BuildStageReadingMapExtract {
				details = append(details, progress.Detail)
			}
		})

		// then
		require.NoError(t, err)
		require.NotEmpty(t, details)
		assert.Equal(t, "Nordeste, cached on "+time.Now().Format("2006-01-02"), details[0])
	})

	t.Run("should resume an unfinished download from where it stopped", func(t *testing.T) {
		// given
		extract := testExtract(t)
		server := newGeofabrikServer(t, extract)
		source := sourceFor(t, server)
		require.NoError(t, os.MkdirAll(source.directory, 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(source.directory, "nordeste.osm.pbf.part"), extract[:40], 0o644))

		// when
		features, err := source.Features(context.Background(), testArea, nil)

		// then
		require.NoError(t, err)
		assert.Equal(t, wantFeatures, rounded(features))
		assert.Equal(t, []string{"bytes=40-"}, server.ranges)
	})

	t.Run("should start over when a resumed download does not match its checksum", func(t *testing.T) {
		// given
		extract := testExtract(t)
		server := newGeofabrikServer(t, extract)
		source := sourceFor(t, server)
		require.NoError(t, os.MkdirAll(source.directory, 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(source.directory, "nordeste.osm.pbf.part"), []byte("an older extract, different"), 0o644))

		// when
		features, err := source.Features(context.Background(), testArea, nil)

		// then
		require.NoError(t, err)
		assert.Equal(t, wantFeatures, rounded(features))
		assert.Equal(t, 2, server.asked("/nordeste-latest.osm.pbf"))
	})

	t.Run("should refuse a download that does not match its checksum, keeping nothing", func(t *testing.T) {
		// given
		server := newGeofabrikServer(t, testExtract(t))
		server.checksum = strings.Repeat("0", 32)
		source := sourceFor(t, server)

		// when
		_, err := source.Features(context.Background(), testArea, nil)

		// then
		assert.ErrorIs(t, err, domain.ErrGeoDataDownloadFailed)
		assert.ErrorContains(t, err, "does not match its checksum")
		assert.NoFileExists(t, filepath.Join(source.directory, "nordeste.osm.pbf"))
		assert.NoFileExists(t, filepath.Join(source.directory, "nordeste.osm.pbf.part"))
	})

	t.Run("should use a stale cached extract when a newer one cannot be downloaded", func(t *testing.T) {
		// given
		server := newGeofabrikServer(t, testExtract(t))
		source := sourceFor(t, server)
		_, err := source.Features(context.Background(), testArea, nil)
		require.NoError(t, err)
		old := time.Now().Add(-60 * 24 * time.Hour)
		require.NoError(t, os.Chtimes(filepath.Join(source.directory, "nordeste.osm.pbf"), old, old))
		server.failExtract = true
		var details []string

		// when
		features, err := source.Features(context.Background(), testArea, func(progress domain.GeoDataBuildProgress) {
			if progress.Stage == domain.BuildStageReadingMapExtract {
				details = append(details, progress.Detail)
			}
		})

		// then
		require.NoError(t, err)
		assert.Equal(t, wantFeatures, rounded(features))
		require.NotEmpty(t, details)
		assert.Contains(t, details[0], "a newer one could not be downloaded")
	})

	t.Run("should fail to download when the extract cannot be had and none is cached", func(t *testing.T) {
		// given
		server := newGeofabrikServer(t, testExtract(t))
		server.failExtract = true
		source := sourceFor(t, server)

		// when
		_, err := source.Features(context.Background(), testArea, nil)

		// then
		assert.ErrorIs(t, err, domain.ErrGeoDataDownloadFailed)
		assert.ErrorContains(t, err, "503")
	})

	t.Run("should fail to download when no region covers the whole area", func(t *testing.T) {
		// given
		server := newGeofabrikServer(t, testExtract(t))
		source := sourceFor(t, server)
		atSea := domain.BoundingBox{MinLatitude: 10, MaxLatitude: 10.1, MinLongitude: -20, MaxLongitude: -19.9}

		// when
		_, err := source.Features(context.Background(), atSea, nil)

		// then
		assert.ErrorIs(t, err, domain.ErrGeoDataDownloadFailed)
		assert.ErrorContains(t, err, "no Geofabrik region covers the whole area")
	})

	t.Run("should say a stopped build was interrupted", func(t *testing.T) {
		// given
		server := newGeofabrikServer(t, testExtract(t))
		source := sourceFor(t, server)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		// when
		_, err := source.Features(ctx, testArea, nil)

		// then
		assert.ErrorIs(t, err, domain.ErrGeoDataBuildInterrupted)
	})

	t.Run("should drop a cached extract that cannot be read only when asked, and say how", func(t *testing.T) {
		// given
		server := newGeofabrikServer(t, testExtract(t))
		source := sourceFor(t, server)
		require.NoError(t, os.MkdirAll(source.directory, 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(source.directory, "nordeste.osm.pbf"), []byte("not an extract"), 0o644))

		// when
		_, err := source.Features(context.Background(), testArea, nil)

		// then
		assert.ErrorIs(t, err, domain.ErrGeoDataDownloadFailed)
		assert.ErrorContains(t, err, "sobrevoo cache clear --confirm")
	})
}

func Test_Source_Download(t *testing.T) {
	t.Run("should give up a download that stops sending, keeping what came to resume from", func(t *testing.T) {
		// given
		extract := testExtract(t)
		server := newGeofabrikServer(t, extract)
		server.stallExtract = true
		source := sourceFor(t, server)
		source.stallTimeout = 200 * time.Millisecond

		// when
		_, err := source.Features(context.Background(), testArea, nil)

		// then
		assert.ErrorIs(t, err, domain.ErrGeoDataDownloadFailed)
		assert.ErrorContains(t, err, "run the build again to resume the download")
		kept, statErr := os.Stat(filepath.Join(source.directory, "nordeste.osm.pbf.part"))
		require.NoError(t, statErr)
		assert.Equal(t, int64(len(extract)/2), kept.Size())
	})

	t.Run("should accept a download that matches the checksum asked again, when a newer extract came out meanwhile", func(t *testing.T) {
		// given
		server := newGeofabrikServer(t, testExtract(t))
		server.staleChecksums = []string{strings.Repeat("1", 32)}
		source := sourceFor(t, server)

		// when
		features, err := source.Features(context.Background(), testArea, nil)

		// then
		require.NoError(t, err)
		assert.Equal(t, wantFeatures, rounded(features))
		assert.Equal(t, 1, server.asked("/nordeste-latest.osm.pbf"))
		assert.Equal(t, 2, server.asked("/nordeste-latest.osm.pbf.md5"))
	})

	t.Run("should always download the region index whole, never resuming it", func(t *testing.T) {
		// given
		server := newGeofabrikServer(t, testExtract(t))
		source := sourceFor(t, server)
		require.NoError(t, os.MkdirAll(source.directory, 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(source.directory, "index-v1.json.part"), []byte(`{"type":"Feat`), 0o644))

		// when
		features, err := source.Features(context.Background(), testArea, nil)

		// then
		require.NoError(t, err)
		assert.Equal(t, wantFeatures, rounded(features))
		assert.Empty(t, server.ranges)
	})
}

func Test_smallestCover(t *testing.T) {
	t.Run("should not take a region whose hole holds part of the area", func(t *testing.T) {
		// given
		holed := region{ID: "holed", Polygons: [][][][2]float64{{
			{{-50, -20}, {-30, -20}, {-30, 0}, {-50, 0}, {-50, -20}},
			{{-39.95, -13.5}, {-39.9, -13.5}, {-39.9, -13.4}, {-39.95, -13.4}, {-39.95, -13.5}},
		}}}
		whole := region{ID: "whole", Polygons: [][][][2]float64{{{{-60, -30}, {-20, -30}, {-20, 10}, {-60, 10}, {-60, -30}}}}}

		// when
		chosen, ok := smallestCover([]region{holed, whole}, testArea)

		// then
		require.True(t, ok)
		require.Len(t, chosen, 1)
		assert.Equal(t, "whole", chosen[0].ID)
	})

	t.Run("should break a tie between regions of the same size by their id", func(t *testing.T) {
		// given
		outline := [][][][2]float64{{{{-50, -20}, {-30, -20}, {-30, 0}, {-50, 0}, {-50, -20}}}}

		// when
		chosen, ok := smallestCover([]region{{ID: "b", Polygons: outline}, {ID: "a", Polygons: outline}}, testArea)

		// then
		require.True(t, ok)
		require.Len(t, chosen, 1)
		assert.Equal(t, "a", chosen[0].ID)
	})

	t.Run("should read an area across a border from the two neighbors, not from the country holding them", func(t *testing.T) {
		// given
		country := region{ID: "brazil", Polygons: square(-75, -35, -30, 6)}
		northeast := region{ID: "nordeste", Parent: "brazil", Polygons: square(-49, -14, -34, -1)}
		southeast := region{ID: "sudeste", Parent: "brazil", Polygons: square(-53, -25, -39, -13.9)}
		border := domain.BoundingBox{MinLatitude: -14.3, MaxLatitude: -13.7, MinLongitude: -40, MaxLongitude: -39.5}

		// when
		chosen, ok := smallestCover([]region{country, southeast, northeast}, border)

		// then
		require.True(t, ok)
		require.Len(t, chosen, 2)
		assert.Equal(t, "nordeste", chosen[0].ID)
		assert.Equal(t, "sudeste", chosen[1].ID)
	})

	t.Run("should read the country when no smaller regions cover the area together", func(t *testing.T) {
		// given
		country := region{ID: "brazil", Polygons: square(-75, -35, -30, 6)}
		northeast := region{ID: "nordeste", Parent: "brazil", Polygons: square(-49, -14, -34, -1)}
		southeast := region{ID: "sudeste", Parent: "brazil", Polygons: square(-53, -25, -39, -14.5)}
		gap := domain.BoundingBox{MinLatitude: -14.6, MaxLatitude: -13.7, MinLongitude: -40, MaxLongitude: -39.5}

		// when
		chosen, ok := smallestCover([]region{country, southeast, northeast}, gap)

		// then
		require.True(t, ok)
		require.Len(t, chosen, 1)
		assert.Equal(t, "brazil", chosen[0].ID)
	})
}

// square is a region outline that is one rectangle, as [longitude,
// latitude].
func square(minLon, minLat, maxLon, maxLat float64) [][][][2]float64 {
	return [][][][2]float64{{{{minLon, minLat}, {maxLon, minLat}, {maxLon, maxLat}, {minLon, maxLat}, {minLon, minLat}}}}
}

func Test_Source_FeaturesAcrossABorder(t *testing.T) {
	// borderArea crosses from the northeast (north of -14) into the
	// southeast (south of -13.9).
	borderArea := domain.BoundingBox{MinLatitude: -14.3, MaxLatitude: -13.7, MinLongitude: -40, MaxLongitude: -39.5}

	t.Run("should read both neighbors and keep a road that both hold once, whole", func(t *testing.T) {
		// given a road crossing the border, held whole by both extracts,
		// a road only in each, and a place each
		crossing := fixtureWay{ID: 100, Nodes: []int64{1, 2, 3}, Tags: map[string]string{"highway": "primary"}}
		north := []fixtureNode{{ID: 1, Lat: -13.8, Lon: -39.8}, {ID: 2, Lat: -14.0, Lon: -39.8}, {ID: 3, Lat: -14.2, Lon: -39.8},
			{ID: 4, Lat: -13.8, Lon: -39.7}, {ID: 5, Lat: -13.75, Lon: -39.7},
			{ID: 20, Lat: -13.8, Lon: -39.6, Tags: map[string]string{"place": "town", "name": "Norte"}}}
		south := []fixtureNode{{ID: 1, Lat: -13.8, Lon: -39.8}, {ID: 2, Lat: -14.0, Lon: -39.8}, {ID: 3, Lat: -14.2, Lon: -39.8},
			{ID: 6, Lat: -14.2, Lon: -39.7}, {ID: 7, Lat: -14.25, Lon: -39.7},
			{ID: 21, Lat: -14.2, Lon: -39.6, Tags: map[string]string{"place": "town", "name": "Sul"}}}
		server := newGeofabrikServer(t, extractBytes(t, north,
			[]fixtureWay{crossing, {ID: 101, Nodes: []int64{4, 5}, Tags: map[string]string{"highway": "track"}}}, nil))
		server.others["sudeste"] = extractBytes(t, south,
			[]fixtureWay{crossing, {ID: 102, Nodes: []int64{6, 7}, Tags: map[string]string{"highway": "residential"}}}, nil)
		source := sourceFor(t, server)
		var regionDetails []string

		// when
		features, err := source.Features(context.Background(), borderArea, func(progress domain.GeoDataBuildProgress) {
			if progress.Stage == domain.BuildStageFindingMapRegion && progress.Detail != "" && !progress.HasTransfer {
				regionDetails = append(regionDetails, progress.Detail)
			}
		})

		// then
		require.NoError(t, err)
		assert.Equal(t, []domain.VectorFeature{
			{Kind: domain.FeatureKindRoad, Class: "primary", Points: []domain.Coordinate{
				coordinate(-13.8, -39.8), coordinate(-14.0, -39.8), coordinate(-14.2, -39.8)}},
			{Kind: domain.FeatureKindRoad, Class: "track", Points: []domain.Coordinate{coordinate(-13.8, -39.7), coordinate(-13.75, -39.7)}},
			{Kind: domain.FeatureKindRoad, Class: "residential", Points: []domain.Coordinate{coordinate(-14.2, -39.7), coordinate(-14.25, -39.7)}},
			{Kind: domain.FeatureKindPlace, Class: "town", Name: "Norte", Points: []domain.Coordinate{coordinate(-13.8, -39.6)}},
			{Kind: domain.FeatureKindPlace, Class: "town", Name: "Sul", Points: []domain.Coordinate{coordinate(-14.2, -39.6)}},
		}, rounded(features))
		assert.Equal(t, []string{"Nordeste (nordeste) + Sudeste (sudeste)"}, regionDetails)
		assert.Zero(t, server.asked("/brazil-latest.osm.pbf"))
	})

	t.Run("should say how big a whole country's extract is before downloading it", func(t *testing.T) {
		// given an area west of every region of Brazil
		server := newGeofabrikServer(t, testExtract(t))
		country := extractBytes(t, nil, nil, nil)
		server.others["brazil"] = country
		source := sourceFor(t, server)
		west := domain.BoundingBox{MinLatitude: -20, MaxLatitude: -19.5, MinLongitude: -70, MaxLongitude: -69.5}
		var details []string

		// when
		_, err := source.Features(context.Background(), west, func(progress domain.GeoDataBuildProgress) {
			if progress.Stage == domain.BuildStageFindingMapRegion && progress.Detail != "" && !progress.HasTransfer {
				details = append(details, progress.Detail)
			}
		})

		// then
		require.NoError(t, err)
		assert.Equal(t, []string{
			"Brazil (brazil)",
			fmt.Sprintf("no smaller regions cover the area, so the extract of all of Brazil is downloaded: %d B", len(country)),
		}, details)
	})
}
