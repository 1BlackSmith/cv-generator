package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDecodeResumeRejectsTrailingJSON(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/api/pdf", strings.NewReader(`{"name":"Test"}{"name":"Other"}`))
	response := httptest.NewRecorder()
	if _, ok := decodeResume(response, request); ok {
		t.Fatal("trailing JSON was accepted")
	}
	if response.Code != http.StatusBadRequest {
		t.Fatalf("unexpected status: %d", response.Code)
	}
}

func TestDecodeResumeRejectsOversizedBody(t *testing.T) {
	body := `{"name":"Test","photo":"` + strings.Repeat("a", maxRequestBody) + `"}`
	request := httptest.NewRequest(http.MethodPost, "/api/pdf", strings.NewReader(body))
	response := httptest.NewRecorder()
	if _, ok := decodeResume(response, request); ok {
		t.Fatal("oversized body was accepted")
	}
	if response.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("unexpected status: %d", response.Code)
	}
}
