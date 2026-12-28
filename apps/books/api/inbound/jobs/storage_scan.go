package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"tools.xdoubleu.com/apps/books/api/internal/services/storage"
	"tools.xdoubleu.com/platform/api/domain"
)

const (
	// scanInterval is how often the whole bucket is walked.
	scanInterval = 24 * time.Hour
	// staleUploadAge is how old a temp upload must be before it counts as
	// leaked (the upload flow normally finalizes within minutes).
	staleUploadAge = 7 * 24 * time.Hour
	// orphanGracePeriod: an upload writes its R2 object before its book_files row
	// commits, so a fresh object can look orphaned. Short, since this bounds an
	// actual delete (staleUploadAge only reports).
	orphanGracePeriod = 1 * time.Hour
	booksPrefix       = "books/"
	uploadsMarker     = "/uploads/"
	coverSuffix       = "/cover.jpg"
	coverMissing      = "/cover.missing"
	// maxOrphanKeys caps how many orphaned keys a snapshot retains — OrphanCount
	// still tallies every orphan found, only the sample list truncates.
	maxOrphanKeys = 50
	// maxDeletes is more than an upload that went wrong leaves behind in a day. More
	// than that means that the database isn't the one of this bucket, or lost rows.
	maxDeletes = 20
)

// objectLister is the slice of objectstore.Client the scan needs to read the
// bucket and delete confirmed orphans past their grace period.
type objectLister interface {
	List(ctx context.Context, prefix string) ([]storage.ObjectInfo, error)
	Delete(ctx context.Context, key string) error
}

// storageKeyLister returns the R2 keys referenced by book files.
type storageKeyLister interface {
	AllStorageKeys(ctx context.Context) ([]string, error)
}

var errManyOrphans = errors.New("too many files without a book: deleted none")

// StorageScanJob looks at the bucket daily: its size, the files that belong to no
// book, which it deletes, and stale uploads. It logs what it found.
type StorageScanJob struct {
	store     objectLister
	bookFiles storageKeyLister
}

func NewStorageScanJob(
	store objectLister,
	bookFiles storageKeyLister,
) *StorageScanJob {
	return &StorageScanJob{
		store:     store,
		bookFiles: bookFiles,
	}
}

func (j *StorageScanJob) ID() string { return "books-storage-scan" }

func (j *StorageScanJob) RunEvery() time.Duration { return scanInterval }

func (j *StorageScanJob) Run(ctx context.Context, logger *slog.Logger) error {
	_, err := j.Scan(ctx, logger)
	return err
}

// Scan is Run that also returns what it found.
func (j *StorageScanJob) Scan(
	ctx context.Context, logger *slog.Logger,
) (*domain.StorageSnapshot, error) {
	// The files first: one that is added in between then counts as young.
	objects, err := j.store.List(ctx, "")
	if err != nil {
		return nil, err
	}

	keys, err := j.bookFiles.AllStorageKeys(ctx)
	if err != nil {
		return nil, err
	}
	referenced := make(map[string]bool, len(keys))
	for _, k := range keys {
		referenced[k] = true
	}

	snap, deletable := buildSnapshot(objects, referenced, time.Now())

	if len(deletable) > maxDeletes {
		return &snap, fmt.Errorf("%w: %d", errManyOrphans, len(deletable))
	}
	for _, obj := range deletable {
		if delErr := storage.DeleteWithRetry(ctx, j.store, obj.Key); delErr != nil {
			logger.ErrorContext(ctx, "failed to delete orphaned object",
				slog.String("key", obj.Key),
				slog.Any("error", delErr),
			)
			continue
		}
		snap.DeletedOrphanCount++
		snap.DeletedOrphanSizeBytes += obj.Size
	}

	logger.InfoContext(ctx, "storage scan complete",
		slog.Int64("bytes", snap.TotalSizeBytes),
		slog.Int64("objects", snap.ObjectCount),
		slog.Int64("orphans", snap.OrphanCount),
		slog.Int64("stale_uploads", snap.StaleUploadCount),
		slog.Int64("orphans_deleted", snap.DeletedOrphanCount),
	)

	return &snap, nil
}

// buildSnapshot aggregates a listing and returns the orphans past
// orphanGracePeriod for deletion. Pure, for unit testing.
func buildSnapshot(
	objects []storage.ObjectInfo,
	referenced map[string]bool,
	now time.Time,
) (domain.StorageSnapshot, []storage.ObjectInfo) {
	prefixes := map[string]*domain.PrefixStat{}
	snap := domain.StorageSnapshot{
		ScannedAt:              now,
		TotalSizeBytes:         0,
		ObjectCount:            0,
		OrphanSizeBytes:        0,
		OrphanCount:            0,
		StaleUploadSizeBytes:   0,
		StaleUploadCount:       0,
		PrefixBreakdown:        nil,
		OrphanKeys:             nil,
		DeletedOrphanSizeBytes: 0,
		DeletedOrphanCount:     0,
	}
	var deletable []storage.ObjectInfo

	for _, obj := range objects {
		snap.TotalSizeBytes += obj.Size
		snap.ObjectCount++

		p := topPrefix(obj.Key)
		stat, ok := prefixes[p]
		if !ok {
			stat = &domain.PrefixStat{Prefix: p, SizeBytes: 0, Count: 0}
			prefixes[p] = stat
		}
		stat.SizeBytes += obj.Size
		stat.Count++

		if isOrphan(obj.Key, referenced) {
			snap.OrphanSizeBytes += obj.Size
			snap.OrphanCount++
			if len(snap.OrphanKeys) < maxOrphanKeys {
				snap.OrphanKeys = append(snap.OrphanKeys, obj.Key)
			}
			if now.Sub(obj.LastModified) > orphanGracePeriod {
				deletable = append(deletable, obj)
			}
		}
		if isStaleUpload(obj, now) {
			snap.StaleUploadSizeBytes += obj.Size
			snap.StaleUploadCount++
		}
	}

	snap.PrefixBreakdown = make([]domain.PrefixStat, 0, len(prefixes))
	for _, stat := range prefixes {
		snap.PrefixBreakdown = append(snap.PrefixBreakdown, *stat)
	}
	return snap, deletable
}

// isOrphan reports an unreferenced books/<id>/… object; cover caches and
// markers never count.
func isOrphan(key string, referenced map[string]bool) bool {
	if !strings.HasPrefix(key, booksPrefix) {
		return false
	}
	if strings.HasSuffix(key, coverSuffix) || strings.HasSuffix(key, coverMissing) {
		return false
	}
	return !referenced[key]
}

func isStaleUpload(obj storage.ObjectInfo, now time.Time) bool {
	if !strings.Contains(obj.Key, uploadsMarker) {
		return false
	}
	return now.Sub(obj.LastModified) > staleUploadAge
}

// topPrefix returns the first path segment of a key (e.g. "books", "users"),
// falling back to "(root)" for keys with no slash.
func topPrefix(key string) string {
	if idx := strings.IndexByte(key, '/'); idx != -1 {
		return key[:idx]
	}
	return "(root)"
}
