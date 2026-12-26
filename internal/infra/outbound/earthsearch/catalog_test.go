package earthsearch

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/waliqueiroz/sobrevoo/internal/domain"
)

var testArea = domain.BoundingBox{
	MinLatitude: -13.5, MaxLatitude: -13.4,
	MinLongitude: -40.0, MaxLongitude: -39.9,
}

// catalogServing returns a Catalog talking to a test server that answers
// body with status, and where the request it received is kept.
func catalogServing(t *testing.T, status int, body string) (Catalog, *[]byte) {
	t.Helper()
	var receivedBody []byte
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedBody, _ = io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		io.WriteString(w, body)
	}))
	t.Cleanup(server.Close)

	catalog := NewCatalog()
	catalog.endpoint = server.URL
	catalog.now = func() time.Time { return time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC) }
	catalog.retryDelay = time.Millisecond
	return catalog, &receivedBody
}

// catalogAnswering returns a Catalog whose server answers each request with
// the next of answers (status and body), repeating the last, and where how
// many requests it received is kept.
func catalogAnswering(t *testing.T, answers ...struct {
	status int
	body   string
}) (Catalog, *int) {
	t.Helper()
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.ReadAll(r.Body)
		answer := answers[min(requests, len(answers)-1)]
		requests++
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(answer.status)
		io.WriteString(w, answer.body)
	}))
	t.Cleanup(server.Close)

	catalog := NewCatalog()
	catalog.endpoint = server.URL
	catalog.now = func() time.Time { return time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC) }
	catalog.retryDelay = time.Millisecond
	return catalog, &requests
}

func answerWith(status int, body string) struct {
	status int
	body   string
} {
	return struct {
		status int
		body   string
	}{status: status, body: body}
}

func Test_Catalog_FindScenes(t *testing.T) {
	t.Run("should search the last twelve months least cloudy first and read the scenes", func(t *testing.T) {
		// given
		catalog, body := catalogServing(t, http.StatusOK, `{
			"type": "FeatureCollection",
			"features": [
				{
					"id": "S2A_24LUL_20261130_0_L2A",
					"bbox": [-40.2, -13.9, -39.2, -12.9],
					"properties": {"datetime": "2026-11-30T13:12:41Z", "eo:cloud_cover": 4.5},
					"assets": {"visual": {"href": "https://example.test/TCI.tif"}}
				},
				{
					"id": "S2B_24LUL_20261210_0_L2A",
					"bbox": [-40.2, -13.9, -39.2, -12.9],
					"properties": {"datetime": "2026-12-10T13:12:41Z", "eo:cloud_cover": 18},
					"assets": {"visual": {"href": "https://example.test/other.tif"}}
				},
				{
					"id": "without-visual",
					"bbox": [-40.2, -13.9, -39.2, -12.9],
					"properties": {"datetime": "2026-12-01T00:00:00Z", "eo:cloud_cover": 1},
					"assets": {}
				},
				{
					"id": "without-date",
					"bbox": [-40.2, -13.9, -39.2, -12.9],
					"properties": {"datetime": "not a date", "eo:cloud_cover": 1},
					"assets": {"visual": {"href": "https://example.test/undated.tif"}}
				}
			]
		}`)

		// when
		scenes, err := catalog.FindScenes(context.Background(), testArea, 20)

		// then
		require.NoError(t, err)
		require.Len(t, scenes, 2, "the scenes a build cannot use are left out")
		assert.Equal(t, domain.SatelliteScene{
			ID:                "S2A_24LUL_20261130_0_L2A",
			Date:              time.Date(2026, 11, 30, 13, 12, 41, 0, time.UTC),
			Imagery:           domain.ImagerySentinel,
			CloudCoverPercent: 4.5,
			ImageURL:          "https://example.test/TCI.tif",
			Footprint: domain.BoundingBox{
				MinLatitude: -13.9, MaxLatitude: -12.9,
				MinLongitude: -40.2, MaxLongitude: -39.2,
			},
		}, scenes[0])
		assert.Equal(t, "S2B_24LUL_20261210_0_L2A", scenes[1].ID)

		var request map[string]any
		require.NoError(t, json.Unmarshal(*body, &request))
		assert.Equal(t, []any{"sentinel-2-l2a"}, request["collections"])
		assert.Equal(t, []any{-40.0, -13.5, -39.9, -13.4}, request["bbox"])
		assert.Equal(t, "2025-12-24T12:00:00Z/2026-12-24T12:00:00Z", request["datetime"])
		assert.Equal(t, map[string]any{
			"eo:cloud_cover": map[string]any{"lte": 20.0},
		}, request["query"])
		assert.Equal(t, []any{
			map[string]any{"field": "properties.eo:cloud_cover", "direction": "asc"},
		}, request["sortby"])
		assert.Equal(t, 500.0, request["limit"])
	})

	t.Run("should read the footprint outline of a Polygon geometry", func(t *testing.T) {
		// given a scene whose footprint is a diagonal strip: its box
		// contains the test area, its outline does not
		catalog, _ := catalogServing(t, http.StatusOK, `{
			"type": "FeatureCollection",
			"features": [{
				"id": "diagonal",
				"bbox": [-40.2, -13.9, -39.2, -12.9],
				"geometry": {"type": "Polygon", "coordinates": [[
					[-40.2, -13.9], [-39.2, -13.9], [-40.2, -12.9], [-40.2, -13.9]
				]]},
				"properties": {"datetime": "2026-11-30T13:12:41Z", "eo:cloud_cover": 4.5},
				"assets": {"visual": {"href": "https://example.test/TCI.tif"}}
			}]
		}`)

		// when
		scenes, err := catalog.FindScenes(context.Background(), testArea, 20)

		// then
		require.NoError(t, err)
		require.Len(t, scenes, 1)
		assert.Equal(t, []domain.FootprintPolygon{{Outer: []domain.Coordinate{
			{Latitude: -13.9, Longitude: -40.2},
			{Latitude: -13.9, Longitude: -39.2},
			{Latitude: -12.9, Longitude: -40.2},
			{Latitude: -13.9, Longitude: -40.2},
		}}}, scenes[0].Outline)
		assert.Equal(t, domain.BoundingBox{
			MinLatitude: -13.9, MaxLatitude: -12.9,
			MinLongitude: -40.2, MaxLongitude: -39.2,
		}, scenes[0].Footprint)
	})

	t.Run("should read a MultiPolygon footprint and derive the box when the catalog states none", func(t *testing.T) {
		// given
		catalog, _ := catalogServing(t, http.StatusOK, `{
			"type": "FeatureCollection",
			"features": [{
				"id": "split",
				"geometry": {"type": "MultiPolygon", "coordinates": [
					[[[-40.2, -13.9], [-39.7, -13.9], [-39.7, -12.9], [-40.2, -12.9], [-40.2, -13.9]]],
					[[[-39.7, -13.9], [-39.2, -13.9], [-39.2, -12.9], [-39.7, -12.9], [-39.7, -13.9]],
					 [[-39.6, -13.8], [-39.5, -13.8], [-39.5, -13.7], [-39.6, -13.8]]]
				]},
				"properties": {"datetime": "2026-11-30T13:12:41Z", "eo:cloud_cover": 4.5},
				"assets": {"visual": {"href": "https://example.test/TCI.tif"}}
			}]
		}`)

		// when
		scenes, err := catalog.FindScenes(context.Background(), testArea, 20)

		// then
		require.NoError(t, err)
		require.Len(t, scenes, 1)
		require.Len(t, scenes[0].Outline, 2)
		assert.Empty(t, scenes[0].Outline[0].Holes)
		require.Len(t, scenes[0].Outline[1].Holes, 1)
		assert.Equal(t, domain.BoundingBox{
			MinLatitude: -13.9, MaxLatitude: -12.9,
			MinLongitude: -40.2, MaxLongitude: -39.2,
		}, scenes[0].Footprint)
	})

	t.Run("should leave out a scene whose geometry cannot be read", func(t *testing.T) {
		// given
		catalog, _ := catalogServing(t, http.StatusOK, `{
			"type": "FeatureCollection",
			"features": [{
				"id": "broken-geometry",
				"bbox": [-40.2, -13.9, -39.2, -12.9],
				"geometry": {"type": "Polygon", "coordinates": "not coordinates"},
				"properties": {"datetime": "2026-11-30T13:12:41Z", "eo:cloud_cover": 4.5},
				"assets": {"visual": {"href": "https://example.test/TCI.tif"}}
			}]
		}`)

		// when
		scenes, err := catalog.FindScenes(context.Background(), testArea, 20)

		// then
		require.NoError(t, err)
		assert.Empty(t, scenes)
	})

	t.Run("should return no scene and no error when the catalog finds none", func(t *testing.T) {
		// given
		catalog, _ := catalogServing(t, http.StatusOK, `{"type":"FeatureCollection","features":[]}`)

		// when
		scenes, err := catalog.FindScenes(context.Background(), testArea, 20)

		// then
		require.NoError(t, err)
		assert.Empty(t, scenes)
	})

	t.Run("should ask once more when the catalog is busy, and succeed", func(t *testing.T) {
		// given
		catalog, requests := catalogAnswering(t,
			answerWith(http.StatusTooManyRequests, `{"code":"TooManyRequests"}`),
			answerWith(http.StatusOK, `{"type":"FeatureCollection","features":[]}`))

		// when
		scenes, err := catalog.FindScenes(context.Background(), testArea, 20)

		// then
		require.NoError(t, err)
		assert.Empty(t, scenes)
		assert.Equal(t, 2, *requests)
	})

	t.Run("should ask once more after a server error, and fail when it stays", func(t *testing.T) {
		// given
		catalog, requests := catalogAnswering(t,
			answerWith(http.StatusServiceUnavailable, `{"code":"Unavailable"}`))

		// when
		_, err := catalog.FindScenes(context.Background(), testArea, 20)

		// then
		assert.ErrorIs(t, err, domain.ErrGeoDataDownloadFailed)
		assert.ErrorContains(t, err, "503")
		assert.Equal(t, 2, *requests, "one retry, no more")
	})

	t.Run("should not retry an answer that is not the catalog being busy", func(t *testing.T) {
		// given
		catalog, requests := catalogAnswering(t,
			answerWith(http.StatusBadRequest, `{"code":"BadRequest"}`))

		// when
		_, err := catalog.FindScenes(context.Background(), testArea, 20)

		// then
		assert.ErrorIs(t, err, domain.ErrGeoDataDownloadFailed)
		assert.ErrorContains(t, err, "400")
		assert.Equal(t, 1, *requests)
	})

	t.Run("should fail as a download when the catalog answers an error", func(t *testing.T) {
		// given
		catalog, _ := catalogServing(t, http.StatusInternalServerError, `{"code":"InternalError"}`)

		// when
		_, err := catalog.FindScenes(context.Background(), testArea, 20)

		// then
		assert.ErrorIs(t, err, domain.ErrGeoDataDownloadFailed)
		assert.ErrorContains(t, err, "500")
	})

	t.Run("should fail as a download when the answer cannot be read", func(t *testing.T) {
		// given
		catalog, _ := catalogServing(t, http.StatusOK, `this is not json`)

		// when
		_, err := catalog.FindScenes(context.Background(), testArea, 20)

		// then
		assert.ErrorIs(t, err, domain.ErrGeoDataDownloadFailed)
	})

	t.Run("should report the interruption when the context is cancelled", func(t *testing.T) {
		// given
		catalog, _ := catalogServing(t, http.StatusOK, `{"features":[]}`)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		// when
		_, err := catalog.FindScenes(ctx, testArea, 20)

		// then
		assert.ErrorIs(t, err, domain.ErrGeoDataBuildInterrupted)
	})
}

func Test_Catalog_FindScenes_Pages(t *testing.T) {
	scene := func(id string) string {
		return `{"id": "` + id + `", "bbox": [-40.2, -13.9, -39.2, -12.9],
			"properties": {"datetime": "2026-11-30T13:12:41Z", "eo:cloud_cover": 4.5},
			"assets": {"visual": {"href": "https://example.test/` + id + `.tif"}}}`
	}

	t.Run("should follow the next page until there is none", func(t *testing.T) {
		// given a catalog answering two pages, the first linking the second
		var bodies []map[string]any
		var server *httptest.Server
		server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var body map[string]any
			require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
			bodies = append(bodies, body)
			w.Header().Set("Content-Type", "application/json")
			if body["next"] == nil {
				io.WriteString(w, `{"features": [`+scene("A")+`], "links": [
					{"rel": "next", "method": "POST", "href": "`+server.URL+`",
					 "body": {"collections": ["sentinel-2-l2a"], "limit": 500, "next": "token-1"}}]}`)
				return
			}
			io.WriteString(w, `{"features": [`+scene("B")+`], "links": [{"rel": "root", "href": "`+server.URL+`"}]}`)
		}))
		t.Cleanup(server.Close)
		catalog := NewCatalog()
		catalog.endpoint = server.URL
		catalog.now = func() time.Time { return time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC) }

		// when
		scenes, err := catalog.FindScenes(context.Background(), testArea, 20)

		// then
		require.NoError(t, err)
		require.Len(t, scenes, 2)
		assert.Equal(t, "A", scenes[0].ID)
		assert.Equal(t, "B", scenes[1].ID)
		require.Len(t, bodies, 2)
		assert.Equal(t, "token-1", bodies[1]["next"], "the second page is asked with the body the link gave")
	})

	t.Run("should not follow a next page at another address", func(t *testing.T) {
		// given
		catalog, requests := catalogAnswering(t, answerWith(http.StatusOK, `{"features": [`+scene("A")+`], "links": [
			{"rel": "next", "method": "POST", "href": "https://elsewhere.example/search", "body": {"next": "token-1"}}]}`))

		// when
		scenes, err := catalog.FindScenes(context.Background(), testArea, 20)

		// then
		require.NoError(t, err)
		assert.Len(t, scenes, 1)
		assert.Equal(t, 1, *requests)
	})

	t.Run("should stop at the page cap", func(t *testing.T) {
		// given a catalog that always links one more page at its own address
		requests := 0
		var server *httptest.Server
		server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			io.ReadAll(r.Body)
			requests++
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, `{"features": [`+scene("A")+`], "links": [
				{"rel": "next", "method": "POST", "href": "`+server.URL+`", "body": {"next": "again"}}]}`)
		}))
		t.Cleanup(server.Close)
		catalog := NewCatalog()
		catalog.endpoint = server.URL

		// when
		scenes, err := catalog.FindScenes(context.Background(), testArea, 20)

		// then
		require.NoError(t, err)
		assert.Equal(t, maxSearchPages, requests)
		assert.Len(t, scenes, maxSearchPages)
	})
}
