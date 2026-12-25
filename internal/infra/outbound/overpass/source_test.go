package overpass

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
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

const testAnswer = `{
	"version": 0.6,
	"elements": [
		{
			"type": "way", "id": 1,
			"tags": {"highway": "primary", "name": "BA-250"},
			"geometry": [{"lat": -13.45, "lon": -39.99}, {"lat": -13.44, "lon": -39.90}]
		},
		{
			"type": "way", "id": 2,
			"tags": {"waterway": "river"},
			"geometry": [{"lat": -13.50, "lon": -39.95}, {"lat": -13.40, "lon": -39.94}]
		},
		{
			"type": "way", "id": 3,
			"tags": {"natural": "water"},
			"geometry": [
				{"lat": -13.48, "lon": -39.96}, {"lat": -13.48, "lon": -39.95},
				{"lat": -13.47, "lon": -39.95}, {"lat": -13.48, "lon": -39.96}
			]
		},
		{
			"type": "way", "id": 4,
			"tags": {"building": "yes"},
			"geometry": [{"lat": -13.45, "lon": -39.94}, {"lat": -13.45, "lon": -39.93}]
		},
		{
			"type": "node", "id": 5, "lat": -13.445, "lon": -39.939,
			"tags": {"place": "village", "name": "Itaquara"}
		},
		{
			"type": "node", "id": 6, "lat": -13.44, "lon": -39.93,
			"tags": {"place": "hamlet"}
		}
	]
}`

// overpassServer answers each request with the next of answers (status and
// body), repeating the last, and keeps what it was asked.
type overpassServer struct {
	requests []url.Values
	agents   []string
	answers  []struct {
		status int
		body   string
	}
}

func serveOverpass(t *testing.T, answers ...struct {
	status int
	body   string
}) (*overpassServer, Source) {
	t.Helper()
	fake := &overpassServer{answers: answers}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		form, _ := url.ParseQuery(string(body))
		fake.requests = append(fake.requests, form)
		fake.agents = append(fake.agents, r.Header.Get("User-Agent"))
		answer := fake.answers[min(len(fake.requests)-1, len(fake.answers)-1)]
		w.WriteHeader(answer.status)
		io.WriteString(w, answer.body)
	}))
	t.Cleanup(server.Close)

	source := NewSource(t.TempDir())
	source.endpoint = server.URL
	source.retryDelay = time.Millisecond
	return fake, source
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

func Test_Source_Features(t *testing.T) {
	t.Run("should read the roads, water and named places of the area", func(t *testing.T) {
		// given
		fake, source := serveOverpass(t, answerWith(http.StatusOK, testAnswer))

		// when
		features, err := source.Features(context.Background(), testArea)

		// then
		require.NoError(t, err)
		require.Len(t, features, 4, "the building and the unnamed place are left out")
		assert.Equal(t, domain.VectorFeature{
			Kind:  domain.FeatureKindRoad,
			Class: "primary",
			Points: []domain.Coordinate{
				{Latitude: -13.45, Longitude: -39.99},
				{Latitude: -13.44, Longitude: -39.90},
			},
		}, features[0])
		assert.Equal(t, domain.FeatureKindWater, features[1].Kind)
		assert.Equal(t, "river", features[1].Class)
		assert.False(t, features[1].Closed)
		assert.Equal(t, domain.FeatureKindWater, features[2].Kind)
		assert.Equal(t, "water", features[2].Class)
		assert.True(t, features[2].Closed)
		assert.Equal(t, domain.VectorFeature{
			Kind:   domain.FeatureKindPlace,
			Class:  "village",
			Name:   "Itaquara",
			Points: []domain.Coordinate{{Latitude: -13.445, Longitude: -39.939}},
		}, features[3])

		require.Len(t, fake.requests, 1)
		query := fake.requests[0].Get("data")
		assert.Contains(t, query, "[out:json][timeout:120];")
		assert.Contains(t, query, "way[highway](-13.5100000,-39.9950000,-13.3850000,-39.8780000);")
		assert.Contains(t, query, "way[waterway](")
		assert.Contains(t, query, "way[natural=water](")
		assert.Contains(t, query, "relation[natural=water](")
		assert.Contains(t, query, "node[place](")
		assert.Contains(t, query, "out geom;")
		assert.Equal(t, "sobrevoo/geodata-build", fake.agents[0])
	})

	t.Run("should assemble the outer ring of a water relation from its member ways", func(t *testing.T) {
		// given a lake mapped as a multipolygon relation: its outer ring
		// split over two ways, out of order and one of them reversed, an
		// inner ring (an island) and a relation that is not water
		_, source := serveOverpass(t, answerWith(http.StatusOK, `{
			"version": 0.6,
			"elements": [
				{
					"type": "relation", "id": 10,
					"tags": {"natural": "water", "type": "multipolygon", "name": "Lagoa"},
					"members": [
						{"type": "way", "ref": 11, "role": "outer", "geometry": [
							{"lat": -13.46, "lon": -39.94}, {"lat": -13.46, "lon": -39.96}, {"lat": -13.48, "lon": -39.96}
						]},
						{"type": "way", "ref": 12, "role": "outer", "geometry": [
							{"lat": -13.48, "lon": -39.96}, {"lat": -13.48, "lon": -39.94}, {"lat": -13.46, "lon": -39.94}
						]},
						{"type": "way", "ref": 13, "role": "inner", "geometry": [
							{"lat": -13.47, "lon": -39.955}, {"lat": -13.47, "lon": -39.945}, {"lat": -13.47, "lon": -39.955}
						]}
					]
				},
				{
					"type": "relation", "id": 20,
					"tags": {"boundary": "administrative", "type": "multipolygon"},
					"members": [
						{"type": "way", "ref": 21, "role": "outer", "geometry": [
							{"lat": -13.50, "lon": -39.99}, {"lat": -13.50, "lon": -39.90}, {"lat": -13.50, "lon": -39.99}
						]}
					]
				}
			]
		}`))

		// when
		features, err := source.Features(context.Background(), testArea)

		// then one closed water feature, the stitched outer ring; the
		// island and the boundary relation are not drawn
		require.NoError(t, err)
		require.Len(t, features, 1)
		assert.Equal(t, domain.VectorFeature{
			Kind:  domain.FeatureKindWater,
			Class: "water",
			Points: []domain.Coordinate{
				{Latitude: -13.46, Longitude: -39.94},
				{Latitude: -13.46, Longitude: -39.96},
				{Latitude: -13.48, Longitude: -39.96},
				{Latitude: -13.48, Longitude: -39.94},
				{Latitude: -13.46, Longitude: -39.94},
			},
			Closed: true,
		}, features[0])
	})

	t.Run("should answer the same area from the cache without asking again", func(t *testing.T) {
		// given
		fake, source := serveOverpass(t, answerWith(http.StatusOK, testAnswer))
		_, err := source.Features(context.Background(), testArea)
		require.NoError(t, err)

		// when the area differs only past the fourth decimal place
		nearlySame := testArea
		nearlySame.MinLatitude -= 0.00001
		features, err := source.Features(context.Background(), nearlySame)

		// then
		require.NoError(t, err)
		assert.Len(t, features, 4)
		assert.Len(t, fake.requests, 1, "Overpass was asked once")

		cached, err := filepath.Glob(filepath.Join(source.cacheDirectory, "overpass-*.json"))
		require.NoError(t, err)
		assert.Len(t, cached, 1)
	})

	t.Run("should fetch again when the cached answer cannot be read", func(t *testing.T) {
		// given
		fake, source := serveOverpass(t, answerWith(http.StatusOK, testAnswer))
		require.NoError(t, os.WriteFile(source.cachePath(testArea), []byte("not json"), 0o644))

		// when
		features, err := source.Features(context.Background(), testArea)

		// then
		require.NoError(t, err)
		assert.Len(t, features, 4)
		assert.Len(t, fake.requests, 1)
	})

	t.Run("should ask once more when Overpass is busy", func(t *testing.T) {
		// given
		fake, source := serveOverpass(t,
			answerWith(http.StatusGatewayTimeout, "busy"),
			answerWith(http.StatusOK, testAnswer))

		// when
		features, err := source.Features(context.Background(), testArea)

		// then
		require.NoError(t, err)
		assert.Len(t, features, 4)
		assert.Len(t, fake.requests, 2)
	})

	t.Run("should fail as a download when Overpass stays busy", func(t *testing.T) {
		// given
		fake, source := serveOverpass(t, answerWith(http.StatusTooManyRequests, "slow down"))

		// when
		_, err := source.Features(context.Background(), testArea)

		// then
		assert.ErrorIs(t, err, domain.ErrGeoDataDownloadFailed)
		assert.ErrorContains(t, err, "429")
		assert.Len(t, fake.requests, 2, "one retry, no more")
	})

	t.Run("should fail as a download when Overpass reports a failed query", func(t *testing.T) {
		// given
		_, source := serveOverpass(t, answerWith(http.StatusOK,
			`{"remark":"runtime error: Query timed out in query at line 1","elements":[]}`))

		// when
		_, err := source.Features(context.Background(), testArea)

		// then
		assert.ErrorIs(t, err, domain.ErrGeoDataDownloadFailed)
		assert.ErrorContains(t, err, "Query timed out")
	})

	t.Run("should report the interruption when the context is cancelled", func(t *testing.T) {
		// given
		_, source := serveOverpass(t, answerWith(http.StatusOK, testAnswer))
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		// when
		_, err := source.Features(ctx, testArea)

		// then
		assert.ErrorIs(t, err, domain.ErrGeoDataBuildInterrupted)
	})
}
