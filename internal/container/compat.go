//go:build linux

package container

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/containerd/errdefs"
)

// AnnotationCompat is an opaque key for a snapshot that suits only forks
// of its own kind. gcr never reads into it: a fork carries the same key or
// it is refused, so the caller decides what "the same kind" means.
//
// It exists because a fork can be given state the snapshot was not taken
// with. An inference server snapshotted with its weight buffers zeroed is
// restored and the weights written into those buffers afterwards, which is
// what lets one snapshot serve every model of the shape it was captured
// at. Nothing in a restore notices when those weights want a different
// graph than the one frozen in the snapshot: the buffers are the right
// size, the restore succeeds, and the server answers fluently and wrongly.
// A digest of whatever shaped the graph -- the model's config, the serving
// flags -- put here makes that a refusal instead, the way gpu.Compatible
// is the refusal for the driver having moved under a snapshot.
//
// Neither side having a key means no check, so snapshots taken before this
// existed still restore.
const AnnotationCompat = "gcr.dev/compat"

// compatFile holds AnnotationCompat in a checkpoint's images, beside the
// GPU info (gpu.File): what a registry carries, and what a restore is
// handed.
const compatFile = "gcr-compat"

// compatKey is the container's AnnotationCompat, "" when it has none.
func (c *Container) compatKey() string {
	if c.spec == nil {
		return ""
	}
	return strings.TrimSpace(c.spec.Annotations[AnnotationCompat])
}

// saveCompat records the container's AnnotationCompat with a checkpoint's
// images.
func (c *Container) saveCompat(images string) error {
	key := c.compatKey()
	if key == "" {
		return nil
	}
	return os.WriteFile(filepath.Join(images, compatFile), []byte(key), 0o600)
}

// checkCompat refuses a fork whose AnnotationCompat is not the key the
// snapshot in images was taken with. want is the fork's own key.
func checkCompat(images, want string) error {
	b, err := os.ReadFile(filepath.Join(images, compatFile))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	had := strings.TrimSpace(string(b))
	switch {
	case had == want:
		return nil
	case had == "":
		return fmt.Errorf("this container has %s=%q and the snapshot was taken without one: %w",
			AnnotationCompat, want, errdefs.ErrFailedPrecondition)
	case want == "":
		return fmt.Errorf("the snapshot was taken with %s=%q and this container has none: %w",
			AnnotationCompat, had, errdefs.ErrFailedPrecondition)
	}
	return fmt.Errorf("the snapshot was taken with %s=%q and this container has %q: %w",
		AnnotationCompat, had, want, errdefs.ErrFailedPrecondition)
}
