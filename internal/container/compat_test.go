//go:build linux

package container

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/containerd/errdefs"
	specs "github.com/opencontainers/runtime-spec/specs-go"
)

// writeCompat puts key in dir the way saveCompat does.
func writeCompat(t *testing.T, dir, key string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, compatFile), []byte(key), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestCheckCompat(t *testing.T) {
	for _, tc := range []struct {
		name, had, want string
		// why, when set, is what the refusal has to name.
		why []string
	}{
		{name: "both none"},
		{name: "same key", had: "sha256:abc", want: "sha256:abc"},
		{name: "trailing newline in the file", had: "sha256:abc\n", want: "sha256:abc"},
		{name: "different keys", had: "sha256:abc", want: "sha256:def",
			why: []string{"sha256:abc", "sha256:def"}},
		{name: "snapshot has one, fork has none", had: "sha256:abc",
			why: []string{"sha256:abc", "has none"}},
		{name: "fork has one, snapshot has none", want: "sha256:def",
			why: []string{"sha256:def", "without one"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if tc.had != "" {
				writeCompat(t, dir, tc.had)
			}
			err := checkCompat(dir, tc.want)
			if len(tc.why) == 0 {
				if err != nil {
					t.Fatalf("checkCompat: %v, want nil", err)
				}
				return
			}
			if !errors.Is(err, errdefs.ErrFailedPrecondition) {
				t.Fatalf("checkCompat: %v, want ErrFailedPrecondition", err)
			}
			for _, w := range tc.why {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("checkCompat: %v, want it to name %q", err, w)
				}
			}
		})
	}
}

// TestSaveCompatRoundTrip is the pair that matters: what a snapshot of a
// container writes is what a fork of it accepts, and a container with no
// annotation leaves no file to check against.
func TestSaveCompatRoundTrip(t *testing.T) {
	for _, key := range []string{"sha256:abc", ""} {
		dir := t.TempDir()
		c := &Container{spec: &specs.Spec{Annotations: map[string]string{AnnotationCompat: key}}}
		if err := c.saveCompat(dir); err != nil {
			t.Fatalf("saveCompat(%q): %v", key, err)
		}
		if _, err := os.Stat(filepath.Join(dir, compatFile)); key == "" && !os.IsNotExist(err) {
			t.Errorf("saveCompat(\"\") wrote %s, want no file", compatFile)
		}
		if err := checkCompat(dir, c.compatKey()); err != nil {
			t.Errorf("checkCompat after saveCompat(%q): %v", key, err)
		}
	}
}

// TestCompatKeyNoSpec: a container restored without a spec has no key,
// rather than panicking on one.
func TestCompatKeyNoSpec(t *testing.T) {
	if got := (&Container{}).compatKey(); got != "" {
		t.Errorf("compatKey with no spec = %q, want \"\"", got)
	}
}
