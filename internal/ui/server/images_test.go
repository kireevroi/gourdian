package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// Two requests for one uncached picture each save a whole copy, and nothing is left half-written.
func TestFetchImageTwiceAtOnce(t *testing.T) {
	body := strings.Repeat("x", 1<<16)
	cdn := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(body)) }))
	defer cdn.Close()
	dest := filepath.Join(t.TempDir(), "img", "hero.png")
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if err := fetchImage(context.Background(), cdn.URL, dest); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if got, _ := os.ReadFile(dest); string(got) != body {
		t.Fatalf("saved %d bytes, want %d", len(got), len(body))
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(dest), "*.tmp")); len(left) > 0 {
		t.Fatalf("temporary files left behind: %v", left)
	}
}

func TestFetchImageRefusesAnOversizedOne(t *testing.T) {
	cdn := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(make([]byte, maxImage+1))
	}))
	defer cdn.Close()
	dest := filepath.Join(t.TempDir(), "big.png")
	if err := fetchImage(context.Background(), cdn.URL, dest); err == nil {
		t.Fatal("an image past the limit was cached cut short")
	}
	if left, _ := os.ReadDir(filepath.Dir(dest)); len(left) > 0 {
		t.Fatalf("files left behind: %v", left)
	}
}
