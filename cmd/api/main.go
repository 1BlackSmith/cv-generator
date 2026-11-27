package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/1BlackSmith/cv-generator/internal/auth"
	"github.com/1BlackSmith/cv-generator/internal/captcha"
	"github.com/1BlackSmith/cv-generator/internal/config"
	"github.com/1BlackSmith/cv-generator/internal/database"
	"github.com/1BlackSmith/cv-generator/internal/document"
	"github.com/1BlackSmith/cv-generator/internal/email"
	"github.com/1BlackSmith/cv-generator/internal/httpapi"
	"github.com/1BlackSmith/cv-generator/internal/pdf"
	"github.com/1BlackSmith/cv-generator/internal/remotemcp"
	"github.com/1BlackSmith/cv-generator/internal/service"
	"github.com/1BlackSmith/cv-generator/internal/storage"
	"github.com/1BlackSmith/cv-generator/internal/templates"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	settings := config.Load()
	databaseConnection, err := database.Open(context.Background(), settings.Database)
	if err != nil {
		logger.Error("initialize PostgreSQL", "error", err)
		os.Exit(1)
	}
	defer databaseConnection.Close()
	authService := auth.New(databaseConnection, settings.Auth)
	if err := authService.EnsureAdmin(context.Background(), settings.Auth.AdminEmail, settings.Auth.AdminPassword); err != nil {
		logger.Error("bootstrap admin", "error", err)
		os.Exit(1)
	}
	documents, err := document.NewRenderer()
	if err != nil {
		logger.Error("initialize HTML renderer", "error", err)
		os.Exit(1)
	}
	pdfPool := pdf.NewPool(settings.PDFWorkers, settings.PDFQueueSize, settings.PDFTimeout, settings.ChromePath)
	defer pdfPool.Close()
	store, err := storage.New(context.Background(), settings.S3)
	if err != nil {
		logger.Error("initialize S3", "error", err)
		os.Exit(1)
	}
	templateStore, err := storage.NewTemplateStore(context.Background(), settings.S3)
	if err != nil {
		logger.Error("initialize templates S3 bucket", "error", err)
		os.Exit(1)
	}
	templateService := templates.New(databaseConnection, templateStore, documents)
	if err := templateService.BootstrapDefault(context.Background()); err != nil {
		logger.Error("bootstrap default template", "error", err)
		os.Exit(1)
	}
	generator := service.NewGenerator(documents, pdfPool, store, templateService)
	captchaVerifier := captcha.New(settings.Captcha)
	emailSender := email.New(settings.Email)
	mcpHandler := remotemcp.New(authService, generator, settings.RateLimit, logger)
	server := &http.Server{
		Addr: settings.Address,
		Handler: httpapi.NewHandler(
			generator, authService, templateService, captchaVerifier, emailSender, mcpHandler, settings.RateLimit,
			logger, settings.DistDir, settings.Auth.CookieSecure,
		),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second,
		WriteTimeout: settings.PDFTimeout + 15*time.Second, IdleTimeout: 120 * time.Second,
		MaxHeaderBytes: 1 << 20,
	}

	shutdownContext, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go func() {
		<-shutdownContext.Done()
		ctx, cancel := context.WithTimeout(context.Background(), settings.ShutdownDelay)
		defer cancel()
		if err := server.Shutdown(ctx); err != nil {
			logger.Error("HTTP shutdown", "error", err)
		}
	}()

	logger.Info("Folio API started", "address", settings.Address, "pdf_workers", settings.PDFWorkers, "pdf_queue", settings.PDFQueueSize)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		logger.Error("HTTP server failed", "error", err)
		os.Exit(1)
	}
}
