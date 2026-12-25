// Package geofabrik implements domain.VectorSource with the OpenStreetMap
// extracts that Geofabrik publishes for every region of the world: the
// roads, water and place names of an area, as data this tool renders
// itself — ready-made map tiles are never downloaded. The smallest region
// whose outline covers the area is picked from Geofabrik's own index of
// regions, its .osm.pbf extract is downloaded once into the cache and
// reused by later builds, and the features of the area are filtered out of
// it locally, so no query service has to answer. It is only ever called by
// "geodata build", the one command that reaches the network.
package geofabrik

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"path/filepath"
	"runtime"
	"time"

	"github.com/waliqueiroz/sobrevoo/internal/domain"
)

// defaultIndexURL is Geofabrik's index of regions, with the outline of
// each one and the address of its extract.
const defaultIndexURL = "https://download.geofabrik.de/index-v1.json"

// userAgent names this tool to Geofabrik.
const userAgent = "sobrevoo/geodata-build"

// cacheSubdirectory is where, under the cache directory, the index and the
// extracts are kept. The cache adapter (internal/infra/outbound/cachedir)
// knows this layout to say what the cache holds.
const cacheSubdirectory = "geofabrik"

// indexFileName is the cached copy of the index of regions.
const indexFileName = "index-v1.json"

// extractSuffix ends the name of every cached extract, and partialSuffix
// that of an extract still being downloaded.
const (
	extractSuffix = ".osm.pbf"
	partialSuffix = ".part"
)

// Source reads map features from Geofabrik extracts. The zero value is not
// usable; build one with NewSource.
type Source struct {
	indexURL string
	client   *http.Client

	// directory holds the cached index and extracts.
	directory string

	// indexMaxAge is how old the cached index may be before it is
	// downloaded again; extractMaxAge the same for an extract. Geofabrik
	// updates its extracts daily, but the roads of an area change slowly,
	// and an extract is hundreds of megabytes.
	indexMaxAge   time.Duration
	extractMaxAge time.Duration

	// stallTimeout is how long a download may go without a byte before it
	// is given up, the .part kept for the next build to resume.
	stallTimeout time.Duration

	// progressInterval is the least time between two reports of how far a
	// transfer got, a field so tests see every report.
	progressInterval time.Duration

	// decoders is how many goroutines decode an extract.
	decoders int

	// bufferMeters is how far beyond the area the nodes of an extract are
	// kept, so a road leaving the area is drawn to its edge instead of
	// stopping at its last node inside.
	bufferMeters float64
}

// NewSource creates a Source that downloads from Geofabrik and keeps the
// index and the extracts under cacheDirectory.
func NewSource(cacheDirectory string) Source {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.DialContext = (&net.Dialer{Timeout: 30 * time.Second}).DialContext
	transport.ResponseHeaderTimeout = 60 * time.Second
	return Source{
		indexURL: defaultIndexURL,
		// no overall timeout: an extract can take many minutes to download;
		// the context stops it, and a stalled server is caught by the
		// header timeout above
		client:           &http.Client{Transport: transport},
		directory:        filepath.Join(cacheDirectory, cacheSubdirectory),
		indexMaxAge:      7 * 24 * time.Hour,
		extractMaxAge:    30 * 24 * time.Hour,
		stallTimeout:     60 * time.Second,
		progressInterval: 250 * time.Millisecond,
		decoders:         runtime.GOMAXPROCS(0),
		bufferMeters:     2000,
	}
}

// Features returns the roads, water and named places of area, from the
// extract of the smallest Geofabrik region that covers it, downloading the
// index and the extract only when no fresh copy is in the cache.
func (s Source) Features(ctx context.Context, area domain.BoundingBox, progress func(domain.GeoDataBuildProgress)) ([]domain.VectorFeature, error) {
	if progress == nil {
		progress = func(domain.GeoDataBuildProgress) {}
	}
	if area.CrossesAntimeridian {
		return nil, fmt.Errorf("%w: map features of an area crossing the antimeridian are not supported", domain.ErrGeoDataDownloadFailed)
	}

	progress(domain.GeoDataBuildProgress{Stage: domain.BuildStageFindingMapRegion})
	regions, err := s.index(ctx, progress)
	if err != nil {
		return nil, err
	}
	chosen, ok := smallestCovering(regions, area)
	if !ok {
		return nil, fmt.Errorf("%w: no Geofabrik region covers the whole area %s", domain.ErrGeoDataDownloadFailed, describeArea(area))
	}
	progress(domain.GeoDataBuildProgress{Stage: domain.BuildStageFindingMapRegion, Detail: chosen.label()})

	path, detail, err := s.extract(ctx, chosen, progress)
	if err != nil {
		return nil, err
	}

	buffered, err := area.Expanded(s.bufferMeters)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", domain.ErrGeoDataDownloadFailed, err)
	}
	return s.read(ctx, path, area, buffered, func(transfer domain.TransferProgress) {
		progress(domain.GeoDataBuildProgress{Stage: domain.BuildStageReadingMapExtract, Detail: detail, Transfer: transfer, HasTransfer: true})
	})
}

func describeArea(area domain.BoundingBox) string {
	return fmt.Sprintf("(%.4f, %.4f) to (%.4f, %.4f)", area.MinLatitude, area.MinLongitude, area.MaxLatitude, area.MaxLongitude)
}

// downloadFailed wraps a step of the download that could not be done.
func downloadFailed(step string, cause error) error {
	return fmt.Errorf("%w: %s: %w", domain.ErrGeoDataDownloadFailed, step, cause)
}

// interrupted is the error of a build the user stopped.
func interrupted(cause error) error {
	return fmt.Errorf("%w: %w", domain.ErrGeoDataBuildInterrupted, cause)
}
