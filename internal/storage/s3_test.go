package storage

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/1BlackSmith/cv-generator/internal/config"
)

func TestStoreConfiguresLifecycleOnceAndReturnsLinks(t *testing.T) {
	t.Setenv("AWS_ACCESS_KEY_ID", "test")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "test")
	var mutex sync.Mutex
	var lifecycleGets, lifecyclePuts, objectPuts int
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		body, _ := io.ReadAll(request.Body)
		mutex.Lock()
		defer mutex.Unlock()
		switch {
		case request.Method == http.MethodGet && request.URL.Query().Has("lifecycle"):
			lifecycleGets++
			response.Header().Set("Content-Type", "application/xml")
			response.WriteHeader(http.StatusNotFound)
			_, _ = response.Write([]byte(`<Error><Code>NoSuchLifecycleConfiguration</Code><Message>missing</Message></Error>`))
		case request.Method == http.MethodPut && request.URL.Query().Has("lifecycle"):
			lifecyclePuts++
			if !strings.Contains(string(body), lifecycleRuleID) {
				t.Errorf("lifecycle body does not contain rule: %s", body)
			}
			response.WriteHeader(http.StatusOK)
		case request.Method == http.MethodPut:
			objectPuts++
			if !strings.HasPrefix(string(body), "%PDF") {
				t.Errorf("object is not a PDF: %q", body)
			}
			response.Header().Set("ETag", `"test"`)
			response.WriteHeader(http.StatusOK)
		default:
			http.Error(response, "unexpected request", http.StatusBadRequest)
		}
	}))
	defer server.Close()

	store, err := New(context.Background(), config.S3Config{
		Bucket: "test", Region: "us-east-1", Endpoint: server.URL, Prefix: "cv/",
		ForcePathStyle: true, ManageLifecycle: true, LinkTTL: 24 * time.Hour,
	})
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		stored, err := store.Save(context.Background(), []byte("%PDF-test"), "Test User")
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(stored.PreviewURL, server.URL) || !strings.Contains(stored.DownloadURL, "response-content-disposition=attachment") {
			t.Fatalf("unexpected links: %#v", stored)
		}
	}
	mutex.Lock()
	defer mutex.Unlock()
	if lifecycleGets != 1 || lifecyclePuts != 1 || objectPuts != 2 {
		t.Fatalf("unexpected request counts: get=%d lifecycle_put=%d object_put=%d", lifecycleGets, lifecyclePuts, objectPuts)
	}
}
