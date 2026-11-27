package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/1BlackSmith/cv-generator/internal/config"
	"github.com/1BlackSmith/cv-generator/internal/database"
	"github.com/1BlackSmith/cv-generator/internal/document"
	"github.com/1BlackSmith/cv-generator/internal/mcptools"
	"github.com/1BlackSmith/cv-generator/internal/model"
	"github.com/1BlackSmith/cv-generator/internal/parser"
	"github.com/1BlackSmith/cv-generator/internal/pdf"
	"github.com/1BlackSmith/cv-generator/internal/service"
	"github.com/1BlackSmith/cv-generator/internal/storage"
	"github.com/1BlackSmith/cv-generator/internal/templates"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const maxContentSize = 2 << 20

type generateInput struct {
	Content     string        `json:"content,omitempty" jsonschema:"Unprocessed resume text or Markdown with section headings"`
	ContentPath string        `json:"contentPath,omitempty" jsonschema:"Path to a UTF-8 text or Markdown resume file"`
	Photo       string        `json:"photo,omitempty" jsonschema:"Path to a JPG, PNG, or WebP photo, or an image data URI"`
	Locale      string        `json:"locale,omitempty" jsonschema:"Template language: ru or en; inferred when omitted"`
	CV          *model.Resume `json:"cv,omitempty" jsonschema:"Optional structured resume data"`
	OutputPath  string        `json:"outputPath,omitempty" jsonschema:"Optional local PDF output path"`
	TemplateID  string        `json:"templateId,omitempty" jsonschema:"Selected template ID from list_templates when the catalog is configured. Omit to use the default template"`
}

type generateOutput struct {
	URL         string `json:"url" jsonschema:"Temporary preview URL"`
	PreviewURL  string `json:"previewUrl"`
	DownloadURL string `json:"downloadUrl"`
	ExpiresAt   string `json:"expiresAt" jsonschema:"ISO timestamp when links expire"`
}

func main() {
	ctx := context.Background()
	settings := config.Load()
	documents, err := document.NewRenderer()
	if err != nil {
		fatal(err)
	}
	pdfPool := pdf.NewPool(settings.PDFWorkers, settings.PDFQueueSize, settings.PDFTimeout, settings.ChromePath)
	defer pdfPool.Close()
	store, err := storage.New(ctx, settings.S3)
	if err != nil {
		fatal(err)
	}
	var templateService *templates.Service
	var databaseConnection *database.DB
	if settings.Database.URL != "" {
		databaseConnection, err = database.Open(ctx, settings.Database)
		if err != nil {
			fatal(err)
		}
		defer databaseConnection.Close()
		templateStore, templateErr := storage.NewTemplateStore(ctx, settings.S3)
		if templateErr != nil {
			fatal(templateErr)
		}
		templateService = templates.New(databaseConnection, templateStore, documents)
		if err := templateService.BootstrapDefault(ctx); err != nil {
			fatal(err)
		}
	}
	generator := service.NewGenerator(documents, pdfPool, store, templateService)

	server := newServer(generator, templateService)
	if err := server.Run(ctx, &mcp.StdioTransport{}); err != nil {
		fatal(err)
	}
}

func newServer(generator *service.Generator, catalog *templates.Service) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "folio-cv", Version: "v2.0.0"}, nil)
	if catalog != nil {
		mcptools.AddListTemplates(server, catalog.List)
	}
	mcp.AddTool(server, &mcp.Tool{
		Name: "generate_cv", Description: "Generate an A4 CV PDF from unprocessed text or structured data, store it in S3 for 24 hours, and return preview and download links.",
	}, generateHandler(generator))
	return server
}

func generateHandler(generator *service.Generator) func(context.Context, *mcp.CallToolRequest, generateInput) (*mcp.CallToolResult, generateOutput, error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, input generateInput) (*mcp.CallToolResult, generateOutput, error) {
		if !generator.StorageConfigured() {
			return nil, generateOutput{}, errors.New("S3_BUCKET is not configured")
		}
		resume, err := resolveResume(input)
		if err != nil {
			return nil, generateOutput{}, err
		}
		output, err := generator.PDFWithTemplate(ctx, resume, input.TemplateID)
		if err != nil {
			return nil, generateOutput{}, err
		}
		if input.OutputPath != "" {
			target := input.OutputPath
			if !strings.HasSuffix(strings.ToLower(target), ".pdf") {
				target += ".pdf"
			}
			if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
				return nil, generateOutput{}, fmt.Errorf("create output directory: %w", err)
			}
			if err := os.WriteFile(target, output, 0o600); err != nil {
				return nil, generateOutput{}, fmt.Errorf("write local PDF: %w", err)
			}
		}
		stored, err := generator.Store(ctx, output, resume.Name)
		if err != nil {
			return nil, generateOutput{}, err
		}
		result := generateOutput{URL: stored.URL, PreviewURL: stored.PreviewURL, DownloadURL: stored.DownloadURL, ExpiresAt: stored.ExpiresAt}
		text := fmt.Sprintf("CV is available for 24 hours:\nPreview: %s\nDownload: %s\nExpires at: %s", stored.PreviewURL, stored.DownloadURL, stored.ExpiresAt)
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}, result, nil
	}
}

func resolveResume(input generateInput) (model.Resume, error) {
	if input.Locale != "" && input.Locale != "ru" && input.Locale != "en" {
		return model.Resume{}, errors.New("locale must be ru or en")
	}
	if input.CV != nil {
		resume := *input.CV
		if strings.TrimSpace(resume.Name) == "" {
			return model.Resume{}, errors.New("candidate name is required")
		}
		if input.Locale != "" {
			resume.Locale = input.Locale
		}
		photoSource := input.Photo
		if photoSource == "" {
			photoSource = resume.Photo
		}
		if photoSource != "" {
			photo, err := parser.LoadPhoto(photoSource)
			if err != nil {
				return model.Resume{}, err
			}
			resume.Photo = photo
		}
		return resume, nil
	}
	content := input.Content
	if len(content) > maxContentSize {
		return model.Resume{}, errors.New("resume content must be smaller than 2 MB")
	}
	if content == "" && input.ContentPath != "" {
		file, err := os.Open(input.ContentPath)
		if err != nil {
			return model.Resume{}, fmt.Errorf("open resume content: %w", err)
		}
		defer file.Close()
		data, err := io.ReadAll(io.LimitReader(file, maxContentSize+1))
		if err != nil {
			return model.Resume{}, fmt.Errorf("read resume content: %w", err)
		}
		if len(data) > maxContentSize {
			return model.Resume{}, errors.New("resume content must be smaller than 2 MB")
		}
		content = string(data)
	}
	resume, err := parser.Parse(content, input.Locale)
	if err != nil {
		return model.Resume{}, err
	}
	if input.Photo != "" {
		photo, err := parser.LoadPhoto(input.Photo)
		if err != nil {
			return model.Resume{}, err
		}
		resume.Photo = photo
	}
	return resume, nil
}

func fatal(err error) {
	_, _ = fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
