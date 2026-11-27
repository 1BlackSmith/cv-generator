package storage

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/1BlackSmith/cv-generator/internal/config"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

const maxTemplateSize = 2 << 20

type TemplateStore struct {
	client *s3.Client
	bucket string
	prefix string
}

func NewTemplateStore(ctx context.Context, settings config.S3Config) (*TemplateStore, error) {
	if settings.TemplatesBucket == "" {
		return nil, errors.New("S3_TEMPLATES_BUCKET is not configured")
	}
	awsSettings, err := loadAWSConfig(ctx, settings)
	if err != nil {
		return nil, err
	}
	prefix := strings.Trim(settings.TemplatesPrefix, "/")
	if prefix != "" {
		prefix += "/"
	}
	return &TemplateStore{
		client: newS3Client(awsSettings, settings.Endpoint, settings.ForcePathStyle),
		bucket: settings.TemplatesBucket, prefix: prefix,
	}, nil
}

func (s *TemplateStore) Save(ctx context.Context, key string, source []byte) (string, error) {
	if len(source) == 0 || len(source) > maxTemplateSize {
		return "", errors.New("template must be between 1 byte and 2 MB")
	}
	if key == "" {
		id, err := randomID()
		if err != nil {
			return "", err
		}
		key = id + ".html"
	}
	key = s.prefix + strings.TrimPrefix(key, s.prefix)
	_, err := s.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket: aws.String(s.bucket), Key: aws.String(key), Body: bytes.NewReader(source),
		ContentLength: aws.Int64(int64(len(source))), ContentType: aws.String("text/html; charset=utf-8"),
	})
	if err != nil {
		return "", fmt.Errorf("upload template: %w", err)
	}
	return key, nil
}

func (s *TemplateStore) Get(ctx context.Context, key string) ([]byte, error) {
	result, err := s.client.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(key)})
	if err != nil {
		return nil, fmt.Errorf("download template: %w", err)
	}
	defer result.Body.Close()
	data, err := io.ReadAll(io.LimitReader(result.Body, maxTemplateSize+1))
	if err != nil {
		return nil, fmt.Errorf("read template: %w", err)
	}
	if len(data) > maxTemplateSize {
		return nil, errors.New("stored template exceeds 2 MB")
	}
	return data, nil
}

func (s *TemplateStore) Delete(ctx context.Context, key string) error {
	_, err := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(key)})
	return err
}
