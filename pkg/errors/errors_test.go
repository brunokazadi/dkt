package errors_test

import (
	"errors"
	"testing"

	dkterr "github.com/brunokazadi/dkt/pkg/errors"
)

func TestWrap_PreservesSentinel(t *testing.T) {
	wrapped := dkterr.Wrap(dkterr.ErrContainerNotFound, "id=abc123")

	if !errors.Is(wrapped, dkterr.ErrContainerNotFound) {
		t.Fatal("wrapped error should match sentinel via errors.Is")
	}

	want := "container not found: id=abc123"
	if wrapped.Error() != want {
		t.Errorf("got %q, want %q", wrapped.Error(), want)
	}
}

func TestSentinels_AreDistinct(t *testing.T) {
	if errors.Is(dkterr.ErrDockerUnreachable, dkterr.ErrContainerNotFound) {
		t.Fatal("distinct sentinels should not match")
	}
}
