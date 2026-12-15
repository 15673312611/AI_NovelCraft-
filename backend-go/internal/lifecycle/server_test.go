package lifecycle

import (
	"testing"
	"time"
)

func TestDetachedWorkIncludesNestedTasks(t *testing.T) {
	release := make(chan struct{})
	started := make(chan struct{})
	Start(func() {
		Start(func() { close(started); <-release })
	})
	<-started
	done := make(chan struct{})
	go func() { jobs.Wait(); close(done) }()
	select {
	case <-done:
		t.Fatal("returned before nested task finished")
	case <-time.After(20 * time.Millisecond):
	}
	close(release)
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("failed to drain")
	}
}
