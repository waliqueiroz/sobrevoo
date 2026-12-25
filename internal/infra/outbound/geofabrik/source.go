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
	"strings"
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
// extracts of the smallest Geofabrik regions that together cover it —
// usually one region, two neighbors across a border —, downloading the
// index and an extract only when no fresh copy is in the cache. Before an
// extract of a whole country or continent is downloaded, progress says how
// big it is.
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
	chosen, ok := smallestCover(regions, area)
	if !ok {
		return nil, fmt.Errorf("%w: no Geofabrik region covers the whole area %s", domain.ErrGeoDataDownloadFailed, describeArea(area))
	}
	labels := make([]string, len(chosen))
	for i, member := range chosen {
		labels[i] = member.label()
	}
	progress(domain.GeoDataBuildProgress{Stage: domain.BuildStageFindingMapRegion, Detail: strings.Join(labels, " + ")})

	buffered, err := area.Expanded(s.bufferMeters)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", domain.ErrGeoDataDownloadFailed, err)
	}
	collected := newCollector(area, buffered)
	for i, member := range chosen {
		s.warnIfLarge(ctx, member, regions, progress)
		path, detail, err := s.extract(ctx, member, progress)
		if err != nil {
			return nil, err
		}
		if len(chosen) > 1 {
			detail = fmt.Sprintf("%s (%d of %d)", detail, i+1, len(chosen))
		}
		err = s.read(ctx, path, collected, func(transfer domain.TransferProgress) {
			progress(domain.GeoDataBuildProgress{Stage: domain.BuildStageReadingMapExtract, Detail: detail, Transfer: transfer, HasTransfer: true})
		})
		if err != nil {
			return nil, err
		}
	}
	return collected.features(), nil
}

// warnIfLarge says, before an extract of a whole country or continent is
// downloaded, how big it is: no smaller regions cover the area, and the
// download can take gigabytes. Nothing is said for a fresh cached copy, or
// when the server does not tell the size.
func (s Source) warnIfLarge(ctx context.Context, chosen region, regions []region, progress func(domain.GeoDataBuildProgress)) {
	if depth(chosen, regions) > 1 || s.isFresh(chosen) {
		return
	}
	size, ok := s.size(ctx, chosen.PBF)
	if !ok {
		return
	}
	progress(domain.GeoDataBuildProgress{Stage: domain.BuildStageFindingMapRegion, Detail: fmt.Sprintf(
		"no smaller regions cover the area, so the extract of all of %s is downloaded: %s", chosen.Name, describeSize(size))})
}

// describeSize is a size in bytes as a person reads it.
func describeSize(bytes int64) string {
	const unit = 1024
	value := float64(bytes)
	for _, suffix := range []string{"B", "KiB", "MiB"} {
		if value < unit {
			if suffix == "B" {
				return fmt.Sprintf("%d B", bytes)
			}
			return fmt.Sprintf("%.1f %s", value, suffix)
		}
		value /= unit
	}
	return fmt.Sprintf("%.1f GiB", value)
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
