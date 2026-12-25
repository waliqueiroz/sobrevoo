package geofabrik

import (
	"bufio"
	"context"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/waliqueiroz/sobrevoo/internal/domain"
)

// extract is the path of the cached extract of chosen, downloaded first
// when there is no fresh copy, and the detail progress shows while it is
// read. When a stale copy is there and downloading a new one fails, the
// stale copy serves, and the detail says so.
func (s Source) extract(ctx context.Context, chosen region, progress func(domain.GeoDataBuildProgress)) (string, string, error) {
	path := s.extractPath(chosen)
	info, statErr := os.Stat(path)
	if statErr == nil && time.Since(info.ModTime()) < s.extractMaxAge {
		return path, fmt.Sprintf("%s, cached on %s", chosen.Name, info.ModTime().Format("2006-01-02")), nil
	}

	err := s.download(ctx, chosen.PBF, path, chosen.PBF+".md5", true, func(transfer domain.TransferProgress) {
		progress(domain.GeoDataBuildProgress{Stage: domain.BuildStageDownloadingMapExtract, Detail: chosen.Name, Transfer: transfer, HasTransfer: true})
	})
	if err != nil {
		if statErr != nil || ctx.Err() != nil {
			return "", "", err
		}
		return path, fmt.Sprintf("%s, cached on %s (a newer one could not be downloaded)", chosen.Name, info.ModTime().Format("2006-01-02")), nil
	}
	return path, chosen.Name, nil
}

// extractPath is where the extract of chosen is cached.
func (s Source) extractPath(chosen region) string {
	return filepath.Join(s.directory, extractFileName(chosen.ID))
}

// isFresh says whether a copy of the extract of chosen young enough to
// use is in the cache.
func (s Source) isFresh(chosen region) bool {
	info, err := os.Stat(s.extractPath(chosen))
	return err == nil && time.Since(info.ModTime()) < s.extractMaxAge
}

// size is the size of the file at address, as the server tells it.
func (s Source) size(ctx context.Context, address string) (int64, bool) {
	request, err := http.NewRequestWithContext(ctx, http.MethodHead, address, nil)
	if err != nil {
		return 0, false
	}
	request.Header.Set("User-Agent", userAgent)
	response, err := s.client.Do(request)
	if err != nil {
		return 0, false
	}
	response.Body.Close()
	if response.StatusCode != http.StatusOK || response.ContentLength <= 0 {
		return 0, false
	}
	return response.ContentLength, true
}

// extractFileName is the name the extract of the region with id is cached
// under: the id, which Geofabrik keeps unique, made safe for a file name.
func extractFileName(id string) string {
	safe := strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
			return r
		}
		return '_'
	}, id)
	return safe + extractSuffix
}

// download fetches address into destination, publishing it whole or not at
// all: the bytes go to destination+".part" and only a complete file is
// renamed into place. When resumable, a later download resumes the .part
// from where an interrupted one stopped. When checksumAddress is not empty
// and the server has a checksum there, the file is checked against it. A
// file that does not match is first checked against the checksum asked
// again — Geofabrik publishes a new extract daily, and one may have come
// out during the download — and a resumed file that still does not match
// (the server's copy changed in between) is downloaded again from the
// start, once. report is called with how far the transfer got.
func (s Source) download(ctx context.Context, address, destination, checksumAddress string, resumable bool, report func(domain.TransferProgress)) error {
	if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
		return downloadFailed("creating the cache directory", err)
	}
	expected := ""
	if checksumAddress != "" {
		expected = s.checksum(ctx, checksumAddress)
		if ctx.Err() != nil {
			return interrupted(ctx.Err())
		}
	}

	partial := destination + partialSuffix
	resumed, err := s.fetch(ctx, address, partial, resumable, report)
	if err != nil {
		return err
	}
	if expected != "" {
		actual, err := fileHash(partial)
		if err != nil {
			return downloadFailed("checking the download", err)
		}
		if actual != expected {
			if newer := s.checksum(ctx, checksumAddress); newer != "" {
				expected = newer
			}
		}
		if actual != expected && resumed {
			if _, err := s.fetch(ctx, address, partial, false, report); err != nil {
				return err
			}
			if actual, err = fileHash(partial); err != nil {
				return downloadFailed("checking the download", err)
			}
			if actual != expected {
				if newer := s.checksum(ctx, checksumAddress); newer != "" {
					expected = newer
				}
			}
		}
		if actual != expected {
			_ = os.Remove(partial)
			return fmt.Errorf("%w: the download of %s does not match its checksum", domain.ErrGeoDataDownloadFailed, address)
		}
	}
	if err := os.Rename(partial, destination); err != nil {
		return downloadFailed("keeping the download", err)
	}
	return nil
}

// fetch downloads address into partial, resuming what partial already holds
// when resume allows and the server agrees, and says whether it resumed.
func (s Source) fetch(ctx context.Context, address, partial string, resume bool, report func(domain.TransferProgress)) (bool, error) {
	var offset int64
	if resume {
		if info, err := os.Stat(partial); err == nil {
			offset = info.Size()
		}
	}

	// A server that stops sending in the middle of the body would hang the
	// build for good: the watchdog gives up once no byte has come for
	// stallTimeout, leaving the .part to resume from on the next build.
	watched, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	watchdog := time.AfterFunc(s.stallTimeout, func() { stop(errStalled) })
	defer watchdog.Stop()

	request, err := http.NewRequestWithContext(watched, http.MethodGet, address, nil)
	if err != nil {
		return false, downloadFailed("building the download request", err)
	}
	request.Header.Set("User-Agent", userAgent)
	if offset > 0 {
		request.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
	}
	response, err := s.client.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return false, interrupted(ctx.Err())
		}
		return false, s.stalledOr(watched, address, err)
	}
	defer response.Body.Close()

	flags := os.O_CREATE | os.O_WRONLY
	switch {
	case offset > 0 && response.StatusCode == http.StatusPartialContent:
		flags |= os.O_APPEND
	case offset > 0 && response.StatusCode == http.StatusRequestedRangeNotSatisfiable:
		// what was kept is already the whole file, or the file changed
		// size on the server: start over
		response.Body.Close()
		watchdog.Stop()
		return s.fetch(ctx, address, partial, false, report)
	case response.StatusCode == http.StatusOK:
		flags |= os.O_TRUNC
		offset = 0
	default:
		said, _ := io.ReadAll(io.LimitReader(response.Body, 512))
		return false, fmt.Errorf("%w: downloading %s: the server answered %d: %s",
			domain.ErrGeoDataDownloadFailed, address, response.StatusCode, strings.TrimSpace(string(said)))
	}

	file, err := os.OpenFile(partial, flags, 0o644)
	if err != nil {
		return false, downloadFailed("writing the download", err)
	}
	total := int64(-1)
	if response.ContentLength >= 0 {
		total = offset + response.ContentLength
	}
	counter := &progressWriter{
		done: offset, resumed: offset, total: total, start: time.Now(), interval: s.progressInterval, report: report,
		moved: func() { watchdog.Reset(s.stallTimeout) },
	}
	_, copyErr := io.Copy(io.MultiWriter(file, counter), response.Body)
	closeErr := file.Close()
	counter.flush()
	if copyErr != nil {
		if ctx.Err() != nil {
			return false, interrupted(ctx.Err())
		}
		return false, s.stalledOr(watched, address, copyErr)
	}
	if closeErr != nil {
		return false, downloadFailed("writing the download", closeErr)
	}
	if total >= 0 && counter.done != total {
		return false, fmt.Errorf("%w: downloading %s: the connection closed after %d of %d bytes", domain.ErrGeoDataDownloadFailed, address, counter.done, total)
	}
	return offset > 0, nil
}

// errStalled is why the watchdog stopped a download.
var errStalled = errors.New("no data came for too long")

// stalledOr is the error of a download that failed with err: one the
// watchdog stopped says so, and that the next build resumes it.
func (s Source) stalledOr(watched context.Context, address string, err error) error {
	if errors.Is(context.Cause(watched), errStalled) {
		return fmt.Errorf("%w: downloading %s: no data came for %s; run the build again to resume the download",
			domain.ErrGeoDataDownloadFailed, address, s.stallTimeout)
	}
	return downloadFailed("downloading "+address, err)
}

// checksum is the MD5 sum Geofabrik publishes at address ("<hex>  <file>"),
// or empty when it cannot be had — the download then goes unchecked.
func (s Source) checksum(ctx context.Context, address string) string {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return ""
	}
	request.Header.Set("User-Agent", userAgent)
	response, err := s.client.Do(request)
	if err != nil {
		return ""
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return ""
	}
	line, err := bufio.NewReader(io.LimitReader(response.Body, 1024)).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return ""
	}
	fields := strings.Fields(line)
	if len(fields) == 0 || len(fields[0]) != 32 {
		return ""
	}
	if _, err := hex.DecodeString(fields[0]); err != nil {
		return ""
	}
	return strings.ToLower(fields[0])
}

// fileHash is the MD5 sum of the file at path, in lower-case hex.
func fileHash(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := md5.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

// progressWriter counts the bytes of a transfer and reports how far it got,
// at most once per interval, and once more at the end (flush).
type progressWriter struct {
	done, total int64
	resumed     int64
	start       time.Time
	interval    time.Duration
	last        time.Time
	report      func(domain.TransferProgress)

	// moved is called whenever bytes come, to hold off the watchdog.
	moved func()
}

func (w *progressWriter) Write(p []byte) (int, error) {
	w.done += int64(len(p))
	if w.moved != nil && len(p) > 0 {
		w.moved()
	}
	if now := time.Now(); now.Sub(w.last) >= w.interval {
		w.last = now
		w.emit()
	}
	return len(p), nil
}

func (w *progressWriter) flush() { w.emit() }

func (w *progressWriter) emit() {
	if w.report == nil {
		return
	}
	total := w.total
	if total < 0 {
		total = 0
	}
	w.report(domain.TransferProgress{Done: w.done, Total: total, Elapsed: time.Since(w.start), Resumed: w.resumed})
}
