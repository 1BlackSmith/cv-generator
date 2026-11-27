package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/1BlackSmith/cv-generator/internal/config"
	"github.com/1BlackSmith/cv-generator/internal/document"
	"github.com/1BlackSmith/cv-generator/internal/pdf"
	"github.com/1BlackSmith/cv-generator/internal/service"
	"github.com/1BlackSmith/cv-generator/internal/storage"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestGenerateCVToolEndToEnd(t *testing.T) {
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
	t.Setenv("AWS_ACCESS_KEY_ID", "test")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "test")
	var uploaded atomic.Bool
	s3Server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		body, _ := io.ReadAll(request.Body)
		if request.Method != http.MethodPut || !strings.HasPrefix(string(body), "%PDF") {
			http.Error(response, "invalid upload", http.StatusBadRequest)
			return
		}
		uploaded.Store(true)
		response.Header().Set("ETag", `"test"`)
		response.WriteHeader(http.StatusOK)
	}))
	defer s3Server.Close()

	documents, err := document.NewRenderer()
	if err != nil {
		t.Fatal(err)
	}
	pool := pdf.NewPool(1, 1, 20*time.Second, chromePath)
	defer pool.Close()
	store, err := storage.New(context.Background(), config.S3Config{
		Bucket: "test", Region: "us-east-1", Endpoint: s3Server.URL, Prefix: "cv/",
		ForcePathStyle: true, ManageLifecycle: false, LinkTTL: 24 * time.Hour,
	})
	if err != nil {
		t.Fatal(err)
	}
	server := newServer(service.NewGenerator(documents, pool, store), nil)
	clientTransport, serverTransport := mcp.NewInMemoryTransports()
	serverSession, err := server.Connect(context.Background(), serverTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer serverSession.Close()
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "v1"}, nil)
	clientSession, err := client.Connect(context.Background(), clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer clientSession.Close()

	result, err := clientSession.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "generate_cv",
		Arguments: map[string]any{
			"content": "Test User\nBackend Engineer\nBerlin\nuser@example.com\n\nSUMMARY\nBuilds reliable systems.",
			"locale":  "en",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.IsError || !uploaded.Load() {
		t.Fatalf("tool failed: %#v", result)
	}
	structured, ok := result.StructuredContent.(map[string]any)
	if !ok || !strings.HasPrefix(structured["url"].(string), s3Server.URL) {
		t.Fatalf("structured URL is missing: %#v", result.StructuredContent)
	}
}
