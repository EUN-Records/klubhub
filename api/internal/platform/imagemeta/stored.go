package imagemeta

import (
	"bytes"
	"context"
	"fmt"
	"image"
	_ "image/jpeg" // decoders for the size check in CleanStored
	_ "image/png"
	"io"
	"net/http"
	"strings"
)

// doneKey marks a bucket whose old images were already cleaned.
const doneKey = "maintenance/image-metadata-stripped-v1"

// Store is what CleanStored needs from object storage.
type Store interface {
	ListObjects(ctx context.Context, bucket, prefix string) ([]string, error)
	GetObject(ctx context.Context, bucket, key string) (io.ReadCloser, error)
	PutObject(ctx context.Context, bucket, key string, r io.Reader, size int64, contentType string) error
}

// CleanStored strips the images uploaded before uploads were stripped, once
// per bucket. An image it cannot read is left alone and counted as skipped; a
// storage error stops it, and the next start tries again.
func CleanStored(ctx context.Context, s Store, bucket string, prefixes ...string) (cleaned, skipped int, err error) {
	done, err := s.ListObjects(ctx, bucket, doneKey)
	if err != nil || len(done) > 0 {
		return 0, 0, err
	}
	for _, prefix := range prefixes {
		keys, err := s.ListObjects(ctx, bucket, prefix)
		if err != nil {
			return cleaned, skipped, fmt.Errorf("list %s: %w", prefix, err)
		}
		for _, key := range keys {
			data, err := read(ctx, s, bucket, key)
			if err != nil {
				return cleaned, skipped, fmt.Errorf("read %s: %w", key, err)
			}
			clean, err := Strip(data)
			if err != nil || !sameSize(data, clean) {
				skipped++
				continue
			}
			if bytes.Equal(clean, data) {
				continue
			}
			if err := s.PutObject(ctx, bucket, key, bytes.NewReader(clean), int64(len(clean)), http.DetectContentType(clean)); err != nil {
				return cleaned, skipped, fmt.Errorf("write %s: %w", key, err)
			}
			cleaned++
		}
	}
	return cleaned, skipped, s.PutObject(ctx, bucket, doneKey, strings.NewReader("done"), 4, "text/plain")
}

func read(ctx context.Context, s Store, bucket, key string) ([]byte, error) {
	rc, err := s.GetObject(ctx, bucket, key)
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(rc)
}

// sameSize guards the only copy of a photo: never overwrite it with something
// that no longer opens as the same picture.
func sameSize(a, b []byte) bool {
	ca, _, errA := image.DecodeConfig(bytes.NewReader(a))
	cb, _, errB := image.DecodeConfig(bytes.NewReader(b))
	return errA == nil && errB == nil && ca.Width == cb.Width && ca.Height == cb.Height
}
