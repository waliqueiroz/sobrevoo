package inpe

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/waliqueiroz/sobrevoo/internal/domain"
)

// testArea is a detail area around Itaquara, inside the footprint the
// scenes of the tests declare.
var testArea = domain.BoundingBox{
	MinLatitude: -13.54, MaxLatitude: -13.39,
	MinLongitude: -40.00, MaxLongitude: -39.85,
}

// thumbnailPNG is a 100x100 thumbnail of one color, the way the catalog
// publishes one for a scene.
func thumbnailPNG(t *testing.T, fill color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 100, 100))
	for y := range 100 {
		for x := range 100 {
			img.SetRGBA(x, y, fill)
		}
	}
	var encoded bytes.Buffer
	require.NoError(t, png.Encode(&encoded, img))
	return encoded.Bytes()
}

// featureJSON is one scene of a search answer, with the null cloud cover
// the INPE catalog states.
func featureJSON(id, datetime, thumbnail string) string {
	return fmt.Sprintf(`{
		"id": %q,
		"bbox": [-40.6, -14.1, -39.3, -12.9],
		"geometry": {"type": "Polygon", "coordinates": [[
			[-40.6, -14.1], [-39.3, -14.1], [-39.3, -12.9], [-40.6, -12.9], [-40.6, -14.1]
		]]},
		"properties": {"datetime": %q, "eo:cloud_cover": null},
		"assets": {
			"tci": {"href": "https://example.test/%s.tif"},
			"thumbnail": {"href": %q}
		}
	}`, id, datetime, id, thumbnail)
}

func Test_Catalog_FindScenes(t *testing.T) {
	t.Run("should search the whole archive most recent first and estimate cloud from the thumbnail", func(t *testing.T) {
		// given
		var asked map[string]any
		var server *httptest.Server
		landscape := thumbnailPNG(t, color.RGBA{R: 90, G: 110, B: 70, A: 255})
		server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodGet {
				_, _ = w.Write(landscape)
				return
			}
			require.NoError(t, json.NewDecoder(r.Body).Decode(&asked))
			fmt.Fprintf(w, `{"features": [%s], "links": []}`,
				featureJSON("CBERS4A_WPM_PCA_RGB321_20261108_197_130", "2026-11-08T13:00:00Z", server.URL+"/thumbnail.png"))
		}))
		defer server.Close()
		catalog := Catalog{endpoint: server.URL, client: server.Client(), retryDelay: time.Millisecond}

		// when
		scenes, err := catalog.FindScenes(context.Background(), testArea, 20)

		// then
		require.NoError(t, err)
		require.Len(t, scenes, 1)
		assert.Equal(t, "CBERS4A_WPM_PCA_RGB321_20261108_197_130", scenes[0].ID)
		assert.Equal(t, domain.ImageryCBERS, scenes[0].Imagery)
		assert.True(t, scenes[0].CloudCoverEstimated)
		assert.Equal(t, 0.0, scenes[0].CloudCoverPercent)
		assert.Equal(t, "https://example.test/CBERS4A_WPM_PCA_RGB321_20261108_197_130.tif", scenes[0].ImageURL)
		require.Len(t, scenes[0].Outline, 1)

		assert.Equal(t, []any{"CB4A-WPM-PCA-FUSED-1"}, asked["collections"])
		_, hasDatetime := asked["datetime"]
		assert.False(t, hasDatetime, "the sparse archive is searched whole, with no date window")
		_, hasQuery := asked["query"]
		assert.False(t, hasQuery, "the catalog states no cloud cover to query by")
	})

	t.Run("should leave out a scene whose estimated cloud is over the limit", func(t *testing.T) {
		// given
		var server *httptest.Server
		cloud := thumbnailPNG(t, color.RGBA{R: 240, G: 238, B: 242, A: 255})
		server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodGet {
				_, _ = w.Write(cloud)
				return
			}
			fmt.Fprintf(w, `{"features": [%s], "links": []}`,
				featureJSON("cloudy", "2026-10-08T13:00:00Z", server.URL+"/thumbnail.png"))
		}))
		defer server.Close()
		catalog := Catalog{endpoint: server.URL, client: server.Client(), retryDelay: time.Millisecond}

		// when
		scenes, err := catalog.FindScenes(context.Background(), testArea, 20)

		// then
		require.NoError(t, err)
		assert.Empty(t, scenes)
	})

	t.Run("should estimate the cloud of the detail window, not of the whole scene", func(t *testing.T) {
		// given a thumbnail cloudy only in its far corner, away from the
		// detail area, which sits in the middle of the footprint
		img := image.NewRGBA(image.Rect(0, 0, 100, 100))
		for y := range 100 {
			for x := range 100 {
				fill := color.RGBA{R: 90, G: 110, B: 70, A: 255}
				if x < 20 && y < 20 {
					fill = color.RGBA{R: 240, G: 238, B: 242, A: 255}
				}
				img.SetRGBA(x, y, fill)
			}
		}
		var encoded bytes.Buffer
		require.NoError(t, png.Encode(&encoded, img))

		var server *httptest.Server
		server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodGet {
				_, _ = w.Write(encoded.Bytes())
				return
			}
			fmt.Fprintf(w, `{"features": [%s], "links": []}`,
				featureJSON("clear-over-track", "2026-11-08T13:00:00Z", server.URL+"/thumbnail.png"))
		}))
		defer server.Close()
		catalog := Catalog{endpoint: server.URL, client: server.Client(), retryDelay: time.Millisecond}

		// when
		scenes, err := catalog.FindScenes(context.Background(), testArea, 20)

		// then
		require.NoError(t, err)
		require.Len(t, scenes, 1)
		assert.Equal(t, 0.0, scenes[0].CloudCoverPercent)
	})

	t.Run("should leave out scenes a build cannot use or cannot estimate", func(t *testing.T) {
		// given
		var server *httptest.Server
		landscape := thumbnailPNG(t, color.RGBA{R: 90, G: 110, B: 70, A: 255})
		server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodGet {
				if r.URL.Path == "/broken.png" {
					_, _ = w.Write([]byte("not a png"))
					return
				}
				_, _ = w.Write(landscape)
				return
			}
			fmt.Fprintf(w, `{"features": [
				{"id": "no-tci", "bbox": [-40.6, -14.1, -39.3, -12.9],
				 "properties": {"datetime": "2026-11-08T13:00:00Z"},
				 "assets": {"thumbnail": {"href": %q}}},
				{"id": "no-thumbnail", "bbox": [-40.6, -14.1, -39.3, -12.9],
				 "properties": {"datetime": "2026-11-08T13:00:00Z"},
				 "assets": {"tci": {"href": "https://example.test/x.tif"}}},
				%s,
				%s
			], "links": []}`,
				server.URL+"/thumbnail.png",
				featureJSON("broken-thumbnail", "2026-10-08T13:00:00Z", server.URL+"/broken.png"),
				featureJSON("usable", "2025-04-29T13:00:00Z", server.URL+"/thumbnail.png"))
		}))
		defer server.Close()
		catalog := Catalog{endpoint: server.URL, client: server.Client(), retryDelay: time.Millisecond}

		// when
		scenes, err := catalog.FindScenes(context.Background(), testArea, 20)

		// then
		require.NoError(t, err)
		require.Len(t, scenes, 1)
		assert.Equal(t, "usable", scenes[0].ID)
	})

	t.Run("should fail as a download when no thumbnail gives an estimate", func(t *testing.T) {
		// given candidates whose thumbnails all answer 500: no cloud was
		// estimated, so the search must not report "no scene within the
		// cloud limit" — the catalog is the unavailable part
		var server *httptest.Server
		server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodGet {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			fmt.Fprintf(w, `{"features": [%s, %s], "links": []}`,
				featureJSON("recent", "2026-11-08T13:00:00Z", server.URL+"/thumbnail.png"),
				featureJSON("older", "2026-10-08T13:00:00Z", server.URL+"/thumbnail.png"))
		}))
		defer server.Close()
		catalog := Catalog{endpoint: server.URL, client: server.Client(), retryDelay: time.Millisecond}

		// when
		_, err := catalog.FindScenes(context.Background(), testArea, 20)

		// then
		assert.ErrorIs(t, err, domain.ErrGeoDataDownloadFailed)
	})

	t.Run("should stop estimating after three thumbnail failures in a row", func(t *testing.T) {
		// given five candidates whose thumbnails all fail: only three
		// are asked, so a dead thumbnail host cannot hold the build
		// candidate after candidate
		asks := 0
		var server *httptest.Server
		server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodGet {
				asks++
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			features := ""
			for i := range 5 {
				if i > 0 {
					features += ", "
				}
				features += featureJSON(fmt.Sprintf("scene-%d", i), "2026-11-08T13:00:00Z", server.URL+"/thumbnail.png")
			}
			fmt.Fprintf(w, `{"features": [%s], "links": []}`, features)
		}))
		defer server.Close()
		catalog := Catalog{endpoint: server.URL, client: server.Client(), retryDelay: time.Millisecond}

		// when
		_, err := catalog.FindScenes(context.Background(), testArea, 20)

		// then
		assert.ErrorIs(t, err, domain.ErrGeoDataDownloadFailed)
		assert.Equal(t, 3, asks)
	})

	t.Run("should bound a hanging thumbnail by its own timeout", func(t *testing.T) {
		// given a thumbnail that never answers, ahead of a usable one:
		// the timeout is one counted failure, not an interruption, so
		// the next candidate is still estimated
		var server *httptest.Server
		landscape := thumbnailPNG(t, color.RGBA{R: 90, G: 110, B: 70, A: 255})
		server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodGet {
				if r.URL.Path == "/hanging.png" {
					<-r.Context().Done()
					return
				}
				_, _ = w.Write(landscape)
				return
			}
			fmt.Fprintf(w, `{"features": [%s, %s], "links": []}`,
				featureJSON("hanging", "2026-11-08T13:00:00Z", server.URL+"/hanging.png"),
				featureJSON("usable", "2026-10-08T13:00:00Z", server.URL+"/thumbnail.png"))
		}))
		defer server.Close()
		catalog := Catalog{
			endpoint: server.URL, client: server.Client(),
			retryDelay: time.Millisecond, thumbnailTimeout: 50 * time.Millisecond,
		}

		// when
		started := time.Now()
		scenes, err := catalog.FindScenes(context.Background(), testArea, 20)

		// then
		assert.NoError(t, err)
		assert.Less(t, time.Since(started), 5*time.Second)
		if assert.Len(t, scenes, 1) {
			assert.Equal(t, "usable", scenes[0].ID)
		}
	})

	t.Run("should not call a thumbnail timeout an interruption", func(t *testing.T) {
		// given only a thumbnail that never answers: nobody stopped
		// the build, so the failure is a download failure the caller
		// can fall back from, never ErrGeoDataBuildInterrupted
		var server *httptest.Server
		server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodGet {
				<-r.Context().Done()
				return
			}
			fmt.Fprintf(w, `{"features": [%s], "links": []}`,
				featureJSON("hanging", "2026-11-08T13:00:00Z", server.URL+"/thumbnail.png"))
		}))
		defer server.Close()
		catalog := Catalog{
			endpoint: server.URL, client: server.Client(),
			retryDelay: time.Millisecond, thumbnailTimeout: 50 * time.Millisecond,
		}

		// when
		_, err := catalog.FindScenes(context.Background(), testArea, 20)

		// then
		assert.ErrorIs(t, err, domain.ErrGeoDataDownloadFailed)
		assert.NotErrorIs(t, err, domain.ErrGeoDataBuildInterrupted)
	})

	t.Run("should ask once more when the catalog is busy", func(t *testing.T) {
		// given
		asks := 0
		var server *httptest.Server
		landscape := thumbnailPNG(t, color.RGBA{R: 90, G: 110, B: 70, A: 255})
		server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodGet {
				_, _ = w.Write(landscape)
				return
			}
			asks++
			if asks == 1 {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			fmt.Fprintf(w, `{"features": [%s], "links": []}`,
				featureJSON("usable", "2026-11-08T13:00:00Z", server.URL+"/thumbnail.png"))
		}))
		defer server.Close()
		catalog := Catalog{endpoint: server.URL, client: server.Client(), retryDelay: time.Millisecond}

		// when
		scenes, err := catalog.FindScenes(context.Background(), testArea, 20)

		// then
		require.NoError(t, err)
		assert.Len(t, scenes, 1)
		assert.Equal(t, 2, asks)
	})

	t.Run("should fail as a download when the catalog cannot be read", func(t *testing.T) {
		// given
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte("not json"))
		}))
		defer server.Close()
		catalog := Catalog{endpoint: server.URL, client: server.Client(), retryDelay: time.Millisecond}

		// when
		_, err := catalog.FindScenes(context.Background(), testArea, 20)

		// then
		assert.ErrorIs(t, err, domain.ErrGeoDataDownloadFailed)
	})

	t.Run("should report an interruption as interrupted, never as a download failure", func(t *testing.T) {
		// given
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			<-r.Context().Done()
		}))
		defer server.Close()
		catalog := Catalog{endpoint: server.URL, client: server.Client(), retryDelay: time.Millisecond}
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		// when
		_, err := catalog.FindScenes(ctx, testArea, 20)

		// then
		assert.ErrorIs(t, err, domain.ErrGeoDataBuildInterrupted)
	})
}
