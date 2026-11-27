package storage

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/1BlackSmith/cv-generator/internal/config"
)

func TestStoreServesSignedPDFThroughPublicOrigin(t *testing.T) {
	t.Setenv("AWS_ACCESS_KEY_ID", "test")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "test")
	const pdf = "%PDF-test"
	publicOrigin := "https://folio.example"
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		if request.Method == http.MethodPut {
			response.WriteHeader(http.StatusOK)
			return
		}
		if !strings.HasPrefix(request.URL.Path, "/private-bucket/cv/") || request.Host == "folio.example" {
			t.Errorf("request was not restored to the private S3 origin: %s %s", request.Host, request.URL.Path)
		}
		query := request.URL.Query()
		if query.Get("X-Amz-Signature") == "changed" {
			http.Error(response, "invalid signature", http.StatusForbidden)
			return
		}
		if query.Get("X-Amz-SignedHeaders") != "host" || query.Get("X-Amz-Expires") != "86400" {
			t.Errorf("missing signed parameters: %s", request.URL.RawQuery)
		}
		response.Header().Set("Content-Disposition", query.Get("response-content-disposition"))
		if request.Header.Get("Range") == "bytes=0-3" {
			response.Header().Set("Content-Range", "bytes 0-3/9")
			response.WriteHeader(http.StatusPartialContent)
			_, _ = io.WriteString(response, pdf[:4])
			return
		}
		_, _ = io.WriteString(response, pdf)
	}))
	defer server.Close()

	store, err := New(context.Background(), config.S3Config{
		Bucket: "private-bucket", Region: "us-east-1", Endpoint: server.URL,
		PublicEndpoint: "https://unused.example", PDFPublicURL: publicOrigin,
		Prefix: "cv/", ForcePathStyle: true, LinkTTL: 24 * time.Hour,
	})
	if err != nil {
		t.Fatal(err)
	}
	stored, err := store.Save(context.Background(), []byte(pdf), "Мария Тестова")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(stored.DownloadURL, publicOrigin+ResumeFilesPath) ||
		!strings.HasPrefix(stored.PreviewURL, publicOrigin+ResumeFilesPath) ||
		stored.URL != stored.PreviewURL {
		t.Fatalf("expected public Folio links: %#v", stored)
	}

	mux := http.NewServeMux()
	mux.Handle("GET "+ResumeFilesPath+"{file}", store.PDFHandler())
	download, err := url.Parse(stored.DownloadURL)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodGet, stored.DownloadURL, nil)
	request.Header.Set("Range", "bytes=0-3")
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusPartialContent || response.Body.String() != pdf[:4] ||
		response.Header().Get("Content-Range") != "bytes 0-3/9" ||
		response.Header().Get("Cache-Control") != "private, no-store" ||
		response.Header().Get("Content-Disposition") != download.Query().Get("response-content-disposition") {
		t.Fatalf("unexpected download: %d %v %q", response.Code, response.Header(), response.Body.String())
	}

	for _, target := range []string{download.Path, download.Path + "?X-Amz-Signature=changed"} {
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, target, nil))
		if response.Code != http.StatusForbidden {
			t.Fatalf("expected invalid PDF link to fail, got %d", response.Code)
		}
	}
}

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
