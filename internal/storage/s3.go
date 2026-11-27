package storage

import (
	"bytes"
	"context"
	"crypto/md5" // #nosec G501 -- S3 lifecycle API requires Content-MD5 for transport integrity.
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/1BlackSmith/cv-generator/internal/config"
	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/smithy-go"
	"github.com/aws/smithy-go/middleware"
	smithyhttp "github.com/aws/smithy-go/transport/http"
)

const lifecycleRuleID = "folio-cv-expire-after-one-day"

type Store struct {
	client          *s3.Client
	presign         *s3.PresignClient
	pdfLinks        *pdfLinks
	bucket          string
	prefix          string
	linkTTL         time.Duration
	manageLifecycle bool
	lifecycleMu     sync.Mutex
	lifecycleReady  bool
}

type StoredResume struct {
	URL         string `json:"url"`
	PreviewURL  string `json:"previewUrl"`
	DownloadURL string `json:"downloadUrl"`
	ExpiresAt   string `json:"expiresAt"`
	Key         string `json:"-"`
}

func New(ctx context.Context, settings config.S3Config) (*Store, error) {
	if settings.Bucket == "" {
		return nil, nil
	}
	awsSettings, err := loadAWSConfig(ctx, settings)
	if err != nil {
		return nil, err
	}
	client := newS3Client(awsSettings, settings.Endpoint, settings.ForcePathStyle)
	prefix := strings.Trim(settings.Prefix, "/")
	if prefix == "" && settings.ManageLifecycle {
		return nil, errors.New("S3_PREFIX must not be empty when lifecycle management is enabled")
	}
	if prefix != "" {
		prefix += "/"
	}
	links, err := newPDFLinks(settings, awsSettings.HTTPClient, prefix)
	if err != nil {
		return nil, err
	}
	presignClient := client
	if links == nil && settings.PublicEndpoint != "" {
		presignClient = newS3Client(awsSettings, settings.PublicEndpoint, settings.ForcePathStyle)
	}
	return &Store{
		client: client, presign: s3.NewPresignClient(presignClient), pdfLinks: links, bucket: settings.Bucket, prefix: prefix,
		linkTTL: settings.LinkTTL, manageLifecycle: settings.ManageLifecycle,
	}, nil
}

func (s *Store) PDFHandler() http.Handler {
	if s == nil || s.pdfLinks == nil {
		return nil
	}
	return s.pdfLinks
}

func loadAWSConfig(ctx context.Context, settings config.S3Config) (aws.Config, error) {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.MaxIdleConns = 256
	transport.MaxIdleConnsPerHost = 128
	transport.IdleConnTimeout = 90 * time.Second
	httpClient := &http.Client{Transport: transport, Timeout: 30 * time.Second}

	awsSettings, err := awsconfig.LoadDefaultConfig(ctx,
		awsconfig.WithRegion(settings.Region),
		awsconfig.WithHTTPClient(httpClient),
	)
	if err != nil {
		return aws.Config{}, fmt.Errorf("load AWS config: %w", err)
	}
	return awsSettings, nil
}

func newS3Client(settings aws.Config, endpoint string, pathStyle bool) *s3.Client {
	return s3.NewFromConfig(settings, func(options *s3.Options) {
		if endpoint != "" {
			options.BaseEndpoint = aws.String(endpoint)
		}
		options.UsePathStyle = pathStyle
	})
}

func (s *Store) Save(ctx context.Context, pdf []byte, name string) (StoredResume, error) {
	if s == nil {
		return StoredResume{}, errors.New("S3_BUCKET is not configured")
	}
	if err := s.ensureLifecycle(ctx); err != nil {
		return StoredResume{}, fmt.Errorf("configure S3 lifecycle: %w", err)
	}
	id, err := randomID()
	if err != nil {
		return StoredResume{}, fmt.Errorf("generate object key: %w", err)
	}
	key := s.prefix + id + ".pdf"
	expiresAt := time.Now().UTC().Add(s.linkTTL)
	filename := safeFilename(name) + ".pdf"
	encodedFilename := url.PathEscape(filename)
	inlineDisposition := `inline; filename="resume.pdf"; filename*=UTF-8''` + encodedFilename

	_, err = s.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket:             aws.String(s.bucket),
		Key:                aws.String(key),
		Body:               bytes.NewReader(pdf),
		ContentLength:      aws.Int64(int64(len(pdf))),
		ContentType:        aws.String("application/pdf"),
		ContentDisposition: aws.String(inlineDisposition),
		Expires:            aws.Time(expiresAt),
		Metadata:           map[string]string{"delete-after": expiresAt.Format(time.RFC3339)},
	})
	if err != nil {
		return StoredResume{}, fmt.Errorf("upload PDF: %w", err)
	}
	preview, err := s.presign.PresignGetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(s.bucket), Key: aws.String(key), ResponseContentDisposition: aws.String(inlineDisposition),
	}, s3.WithPresignExpires(s.linkTTL))
	if err != nil {
		return StoredResume{}, fmt.Errorf("presign preview URL: %w", err)
	}
	downloadDisposition := `attachment; filename="resume.pdf"; filename*=UTF-8''` + encodedFilename
	download, err := s.presign.PresignGetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(s.bucket), Key: aws.String(key), ResponseContentDisposition: aws.String(downloadDisposition),
	}, s3.WithPresignExpires(s.linkTTL))
	if err != nil {
		return StoredResume{}, fmt.Errorf("presign download URL: %w", err)
	}
	previewURL, downloadURL := preview.URL, download.URL
	if s.pdfLinks != nil {
		previewURL = s.pdfLinks.publicLink(id+".pdf", previewURL)
		downloadURL = s.pdfLinks.publicLink(id+".pdf", downloadURL)
	}
	return StoredResume{
		URL: previewURL, PreviewURL: previewURL, DownloadURL: downloadURL,
		ExpiresAt: expiresAt.Format(time.RFC3339), Key: key,
	}, nil
}

func (s *Store) ensureLifecycle(ctx context.Context) error {
	if !s.manageLifecycle {
		return nil
	}
	s.lifecycleMu.Lock()
	defer s.lifecycleMu.Unlock()
	if s.lifecycleReady {
		return nil
	}
	rules := make([]types.LifecycleRule, 0, 1)
	current, err := s.client.GetBucketLifecycleConfiguration(ctx, &s3.GetBucketLifecycleConfigurationInput{Bucket: aws.String(s.bucket)})
	if err == nil {
		rules = append(rules, current.Rules...)
	} else {
		var apiError smithy.APIError
		if !errors.As(err, &apiError) || (apiError.ErrorCode() != "NoSuchLifecycleConfiguration" && apiError.ErrorCode() != "NoSuchLifecycleConfigurationException") {
			return err
		}
	}
	filtered := rules[:0]
	for _, rule := range rules {
		if rule.ID == nil || *rule.ID != lifecycleRuleID {
			filtered = append(filtered, rule)
		}
	}
	filtered = append(filtered, types.LifecycleRule{
		ID: aws.String(lifecycleRuleID), Status: types.ExpirationStatusEnabled,
		Filter:     &types.LifecycleRuleFilter{Prefix: aws.String(s.prefix)},
		Expiration: &types.LifecycleExpiration{Days: aws.Int32(1)},
	})
	_, err = s.client.PutBucketLifecycleConfiguration(ctx, &s3.PutBucketLifecycleConfigurationInput{
		Bucket: aws.String(s.bucket), LifecycleConfiguration: &types.BucketLifecycleConfiguration{Rules: filtered},
	}, func(options *s3.Options) {
		options.APIOptions = append(options.APIOptions, addContentMD5)
	})
	if err != nil {
		return err
	}
	s.lifecycleReady = true
	return nil
}

func addContentMD5(stack *middleware.Stack) error {
	return stack.Finalize.Add(middleware.FinalizeMiddlewareFunc("FolioContentMD5", func(
		ctx context.Context, input middleware.FinalizeInput, next middleware.FinalizeHandler,
	) (middleware.FinalizeOutput, middleware.Metadata, error) {
		request, ok := input.Request.(*smithyhttp.Request)
		if !ok || request.GetStream() == nil {
			return next.HandleFinalize(ctx, input)
		}
		body, err := io.ReadAll(request.GetStream())
		if err != nil {
			return middleware.FinalizeOutput{}, middleware.Metadata{}, err
		}
		sum := md5.Sum(body) // #nosec G401 -- required by the S3 protocol, not used cryptographically.
		request, err = request.SetStream(bytes.NewReader(body))
		if err != nil {
			return middleware.FinalizeOutput{}, middleware.Metadata{}, err
		}
		request.Header.Set("Content-MD5", base64.StdEncoding.EncodeToString(sum[:]))
		input.Request = request
		return next.HandleFinalize(ctx, input)
	}), middleware.Before)
}

func randomID() (string, error) {
	data := make([]byte, 16)
	if _, err := rand.Read(data); err != nil {
		return "", err
	}
	return hex.EncodeToString(data), nil
}

var filenameRE = regexp.MustCompile(`[^a-zA-Zа-яА-ЯёЁ0-9-_ ]+`)

func safeFilename(value string) string {
	value = strings.TrimSpace(filenameRE.ReplaceAllString(value, ""))
	value = strings.Join(strings.Fields(value), "-")
	if value == "" {
		return "resume"
	}
	runes := []rune(value)
	if len(runes) > 80 {
		value = string(runes[:80])
	}
	return value
}
