package pdf

import (
	"bytes"
	"context"
	"os/exec"
	"testing"
	"time"
)

func TestPoolRendersAndReusesBrowser(t *testing.T) {
	chromePath := ""
	for _, candidate := range []string{"google-chrome", "chromium", "chromium-browser"} {
		if path, err := exec.LookPath(candidate); err == nil {
			chromePath = path
			break
		}
	}
	if chromePath == "" {
		t.Skip("Chrome or Chromium is not installed")
	}
	pool := NewPool(1, 2, 20*time.Second, chromePath)
	defer pool.Close()
	for range 2 {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		output, err := pool.Render(ctx, []byte(`<!doctype html><style>@page{size:A4}</style><h1>Test</h1>`))
		cancel()
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.HasPrefix(output, []byte("%PDF")) {
			t.Fatalf("unexpected PDF header: %q", output[:min(len(output), 8)])
		}
	}
}
