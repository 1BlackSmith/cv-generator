package storage

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/1BlackSmith/cv-generator/internal/config"
	"github.com/aws/aws-sdk-go-v2/aws"
)

const ResumeFilesPath = "/api/resume-files/"

var pdfObjectName = regexp.MustCompile(`^[0-9a-f]{32}\.pdf$`)

type pdfLinks struct {
	client       aws.HTTPClient
	publicOrigin url.URL
	s3Origin     url.URL
	objectPath   string
}

func newPDFLinks(settings config.S3Config, client aws.HTTPClient, prefix string) (*pdfLinks, error) {
	if settings.PDFPublicURL == "" {
		return nil, nil
	}
	publicOrigin, err := parseOrigin(settings.PDFPublicURL)
	if err != nil {
		return nil, fmt.Errorf("PDF_PUBLIC_BASE_URL: %w", err)
	}
	s3Origin, err := parseOrigin(settings.Endpoint)
	if err != nil {
		return nil, fmt.Errorf("PDF_PUBLIC_BASE_URL requires S3_ENDPOINT: %w", err)
	}
	if !settings.ForcePathStyle {
		return nil, errors.New("PDF_PUBLIC_BASE_URL requires S3_FORCE_PATH_STYLE=true")
	}
	return &pdfLinks{client: client, publicOrigin: publicOrigin, s3Origin: s3Origin, objectPath: "/" + settings.Bucket + "/" + prefix}, nil
}

func parseOrigin(value string) (url.URL, error) {
	origin, err := url.Parse(value)
	if err != nil || (origin.Scheme != "http" && origin.Scheme != "https") ||
		origin.Hostname() == "" || origin.User != nil ||
		(origin.Path != "" && origin.Path != "/") || origin.RawQuery != "" ||
		origin.ForceQuery || origin.Fragment != "" {
		return url.URL{}, errors.New("expected an HTTP or HTTPS origin without a path, query or fragment")
	}
	return *origin, nil
}

func (p *pdfLinks) publicLink(file, signedURL string) string {
	// Keep the S3 query byte-for-byte. The proxy restores the host and path covered by the signature.
	_, query, _ := strings.Cut(signedURL, "?")
	target := p.publicOrigin
	target.Path = ResumeFilesPath + file
	target.RawPath = ""
	target.RawQuery = query
	return target.String()
}

func (p *pdfLinks) ServeHTTP(response http.ResponseWriter, request *http.Request) {
	response.Header().Set("Cache-Control", "private, no-store")
	response.Header().Set("Referrer-Policy", "no-referrer")
	file := request.PathValue("file")
	if !pdfObjectName.MatchString(file) {
		http.NotFound(response, request)
		return
	}
	query := request.URL.Query()
	if query.Get("X-Amz-Signature") == "" {
		http.Error(response, "signed link required", http.StatusForbidden)
		return
	}

	target := p.s3Origin
	target.Path = p.objectPath + file
	target.RawPath = ""
	target.RawQuery = request.URL.RawQuery
	// S3 signs these links for GET. A HEAD request can use the GET response headers.
	upstream, err := http.NewRequestWithContext(request.Context(), http.MethodGet, target.String(), nil)
	if err != nil {
		http.Error(response, "PDF storage unavailable", http.StatusBadGateway)
		return
	}
	if byteRange := request.Header.Get("Range"); byteRange != "" {
		upstream.Header.Set("Range", byteRange)
	}
	result, err := p.client.Do(upstream)
	if err != nil {
		http.Error(response, "PDF storage unavailable", http.StatusBadGateway)
		return
	}
	defer result.Body.Close()
	switch result.StatusCode {
	case http.StatusOK, http.StatusPartialContent:
		response.Header().Set("Content-Type", "application/pdf")
		for _, header := range []string{"Content-Disposition", "Content-Length", "Content-Range", "Accept-Ranges"} {
			if value := result.Header.Get(header); value != "" {
				response.Header().Set(header, value)
			}
		}
		response.WriteHeader(result.StatusCode)
		if request.Method != http.MethodHead {
			_, _ = io.Copy(response, result.Body)
		}
	case http.StatusUnauthorized, http.StatusForbidden:
		http.Error(response, "invalid or expired PDF link", http.StatusForbidden)
	case http.StatusNotFound:
		http.NotFound(response, request)
	case http.StatusRequestedRangeNotSatisfiable:
		response.Header().Set("Content-Range", result.Header.Get("Content-Range"))
		http.Error(response, "invalid PDF range", result.StatusCode)
	default:
		http.Error(response, "PDF storage unavailable", http.StatusBadGateway)
	}
}
