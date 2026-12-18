package imgthumb

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"golang.org/x/sync/singleflight"
)

var pngSignature = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1A, '\n'}

// Result describes a ready-to-serve thumbnail file on disk.
type Result struct {
	Path        string
	ContentType string
	ModTime     time.Time
	ETag        string
}

// Option overrides a Cache default.
type Option func(*Cache)

// WithMaxPixels sets the decoded pixel ceiling before rejecting an image.
func WithMaxPixels(n int64) Option {
	return func(c *Cache) {
		if n > 0 {
			c.maxPixels = n
		}
	}
}

// WithMaxSVGBytes sets the size ceiling for passing SVG files through directly.
func WithMaxSVGBytes(n int64) Option {
	return func(c *Cache) {
		if n > 0 {
			c.maxSVGBytes = n
		}
	}
}

// WithQuality sets the JPEG encoding quality (1..100).
func WithQuality(q int) Option {
	return func(c *Cache) {
		if q > 0 && q <= 100 {
			c.quality = q
		}
	}
}

// WithConcurrency sets how many images may decode and resize in parallel.
func WithConcurrency(n int) Option {
	return func(c *Cache) {
		if n > 0 {
			c.sem = make(chan struct{}, n)
		}
	}
}

// Cache generates thumbnails on demand and persists them in a sharded directory.
// Concurrent requests for the same version coalesce via singleflight, and total
// parallel decodes are bounded by a semaphore to keep memory and CPU predictable.
type Cache struct {
	dir         string
	maxPixels   int64
	maxSVGBytes int64
	quality     int
	sem         chan struct{}
	group       singleflight.Group
}

const (
	// cacheShardCount spreads thumbnails across 256 two-hex-digit subdirectories.
	cacheShardCount = 256
	// semaphoreWaitTimeout bounds waiting for a decode slot shared by coalesced requests.
	semaphoreWaitTimeout = 30 * time.Second

	// defaultConcurrency keeps thumbnail decoding to a fraction of the CPU count
	// within [minDecodeConcurrency, maxDecodeConcurrency] to bound memory and CPU.
	cpusPerDecode        = 2
	minDecodeConcurrency = 2
	maxDecodeConcurrency = 4
)

func defaultConcurrency() int {
	n := runtime.NumCPU() / cpusPerDecode
	if n < minDecodeConcurrency {
		return minDecodeConcurrency
	}
	if n > maxDecodeConcurrency {
		return maxDecodeConcurrency
	}
	return n
}

func NewCache(dir string, opts ...Option) *Cache {
	c := &Cache{
		dir:         dir,
		maxPixels:   DefaultMaxPixels,
		maxSVGBytes: DefaultMaxSVGBytes,
		quality:     DefaultQuality,
		sem:         make(chan struct{}, defaultConcurrency()),
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

// GetOrCreate returns a cached thumbnail for (id, srcPath, size), creating it
// on disk on a miss. Cache keys include the source's mtime and size so edits
// invalidate automatically while file renames (same id) stay warm.
func (c *Cache) GetOrCreate(ctx context.Context, id uint, srcPath string, size int) (Result, error) {
	if size <= 0 {
		size = DefaultSize
	}

	info, err := os.Stat(srcPath)
	if err != nil {
		return Result{}, err
	}
	if info.IsDir() {
		return Result{}, ErrUnsupported
	}

	mtimeNano := info.ModTime().UnixNano()
	fileSize := info.Size()
	etag := fmt.Sprintf(`"%d-%d-%d-%d"`, id, size, mtimeNano, fileSize)

	if strings.EqualFold(filepath.Ext(srcPath), ".svg") {
		if fileSize > c.maxSVGBytes {
			return Result{}, ErrTooLarge
		}
		return Result{
			Path:        srcPath,
			ContentType: "image/svg+xml",
			ModTime:     info.ModTime(),
			ETag:        etag,
		}, nil
	}

	shardDir := filepath.Join(c.dir, fmt.Sprintf("%02x", id%cacheShardCount))
	fileName := fmt.Sprintf("%d_%d_%d_%d.thumb", id, size, mtimeNano, fileSize)
	cachePath := filepath.Join(shardDir, fileName)

	if ct, ok := probeCacheFile(cachePath); ok {
		return Result{
			Path:        cachePath,
			ContentType: ct,
			ModTime:     info.ModTime(),
			ETag:        etag,
		}, nil
	}

	if err := ctx.Err(); err != nil {
		return Result{}, err
	}

	ch := c.group.DoChan(cachePath, func() (any, error) {
		if ct, ok := probeCacheFile(cachePath); ok {
			return Result{
				Path:        cachePath,
				ContentType: ct,
				ModTime:     info.ModTime(),
				ETag:        etag,
			}, nil
		}

		// Acquire a decode slot with a bounded wait so a cancelled first caller
		// never orphans work shared with other waiting requests.
		waitTimer := time.NewTimer(semaphoreWaitTimeout)
		select {
		case c.sem <- struct{}{}:
			waitTimer.Stop()
		case <-waitTimer.C:
			return Result{}, context.DeadlineExceeded
		}
		defer func() { <-c.sem }()

		return c.buildAndStore(srcPath, shardDir, fileName, cachePath, id, size, info.ModTime(), etag)
	})

	select {
	case res := <-ch:
		if res.Err != nil {
			return Result{}, res.Err
		}
		return res.Val.(Result), nil
	case <-ctx.Done():
		return Result{}, ctx.Err()
	}
}

func (c *Cache) buildAndStore(srcPath, shardDir, fileName, cachePath string, id uint, size int, modTime time.Time, etag string) (Result, error) {
	srcFile, err := os.Open(srcPath)
	if err != nil {
		return Result{}, err
	}
	defer srcFile.Close()

	data, ct, err := Generate(srcFile, size, c.quality, c.maxPixels)
	if err != nil {
		return Result{}, err
	}

	if err := os.MkdirAll(shardDir, 0o755); err != nil {
		return Result{}, fmt.Errorf("mkdir thumb shard: %w", err)
	}

	tmp, err := os.CreateTemp(shardDir, ".tmp-*")
	if err != nil {
		return Result{}, fmt.Errorf("create thumb temp: %w", err)
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmpPath)
		return Result{}, fmt.Errorf("write thumb temp: %w", err)
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpPath)
		return Result{}, fmt.Errorf("close thumb temp: %w", err)
	}
	if err := os.Rename(tmpPath, cachePath); err != nil {
		os.Remove(tmpPath)
		if _, ok := probeCacheFile(cachePath); !ok {
			return Result{}, fmt.Errorf("commit thumb: %w", err)
		}
	}

	removeStaleVersions(shardDir, fmt.Sprintf("%d_%d_", id, size), fileName)

	return Result{
		Path:        cachePath,
		ContentType: ct,
		ModTime:     modTime,
		ETag:        etag,
	}, nil
}

func probeCacheFile(path string) (string, bool) {
	f, err := os.Open(path)
	if err != nil {
		return "", false
	}
	defer f.Close()

	var hdr [8]byte
	n, err := io.ReadFull(f, hdr[:])
	if err != nil && err != io.ErrUnexpectedEOF {
		return "", false
	}
	if n == 0 {
		return "", false
	}
	if n == len(pngSignature) && bytes.Equal(hdr[:], pngSignature) {
		return "image/png", true
	}
	return "image/jpeg", true
}

func removeStaleVersions(shardDir, prefix, keepName string) {
	entries, err := os.ReadDir(shardDir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		name := entry.Name()
		if name == keepName || !strings.HasPrefix(name, prefix) || !strings.HasSuffix(name, ".thumb") {
			continue
		}
		_ = os.Remove(filepath.Join(shardDir, name))
	}
}
