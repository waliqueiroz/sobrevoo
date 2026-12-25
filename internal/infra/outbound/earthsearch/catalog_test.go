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
	return catalog, &receivedBody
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
		assert.Equal(t, 50.0, request["limit"])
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
