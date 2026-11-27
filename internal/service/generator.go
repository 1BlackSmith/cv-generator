package service

import (
	"context"
	"fmt"

	"github.com/1BlackSmith/cv-generator/internal/document"
	"github.com/1BlackSmith/cv-generator/internal/model"
	"github.com/1BlackSmith/cv-generator/internal/pdf"
	"github.com/1BlackSmith/cv-generator/internal/storage"
	"github.com/1BlackSmith/cv-generator/internal/templates"
)

type Generator struct {
	documents *document.Renderer
	pdfs      *pdf.Pool
	storage   *storage.Store
	templates *templates.Service
}

func NewGenerator(documents *document.Renderer, pdfs *pdf.Pool, store *storage.Store, templateServices ...*templates.Service) *Generator {
	var templateService *templates.Service
	if len(templateServices) > 0 {
		templateService = templateServices[0]
	}
	return &Generator{documents: documents, pdfs: pdfs, storage: store, templates: templateService}
}

func (g *Generator) PDF(ctx context.Context, resume model.Resume) ([]byte, error) {
	return g.PDFWithTemplate(ctx, resume, "")
}

func (g *Generator) PDFWithTemplate(ctx context.Context, resume model.Resume, templateID string) ([]byte, error) {
	var html []byte
	var err error
	if g.templates != nil {
		compiled, resolveErr := g.templates.Resolve(ctx, templateID)
		if resolveErr != nil {
			return nil, resolveErr
		}
		html, err = g.documents.RenderCompiled(resume, compiled)
	} else {
		html, err = g.documents.Render(resume)
	}
	if err != nil {
		return nil, fmt.Errorf("render HTML: %w", err)
	}
	output, err := g.pdfs.Render(ctx, html)
	if err != nil {
		return nil, err
	}
	return output, nil
}

func (g *Generator) Generate(ctx context.Context, resume model.Resume) (storage.StoredResume, error) {
	return g.GenerateWithTemplate(ctx, resume, "")
}

func (g *Generator) GenerateWithTemplate(ctx context.Context, resume model.Resume, templateID string) (storage.StoredResume, error) {
	output, err := g.PDFWithTemplate(ctx, resume, templateID)
	if err != nil {
		return storage.StoredResume{}, err
	}
	stored, err := g.storage.Save(ctx, output, resume.Name)
	if err != nil {
		return storage.StoredResume{}, err
	}
	return stored, nil
}

func (g *Generator) Store(ctx context.Context, output []byte, name string) (storage.StoredResume, error) {
	return g.storage.Save(ctx, output, name)
}

func (g *Generator) StorageConfigured() bool {
	return g.storage != nil
}

func (g *Generator) PDFStats() pdf.Stats {
	return g.pdfs.Stats()
}
