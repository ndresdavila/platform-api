package platform

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"

	"github.com/ndresdavila/platform-api/internal/adapters/coreclient"
	"github.com/ndresdavila/platform-api/internal/adapters/gemini"
	"github.com/ndresdavila/platform-api/internal/adapters/http/public"
	"github.com/ndresdavila/platform-api/internal/application"
)

type Config struct {
	HTTPAddr          string
	CoreBaseURL       string
	DefaultTenantSlug string
	UploadDir         string
	GeminiAPIKey      string
	GeminiModel       string
	GeminiBaseURL     string
}

func LoadConfig() Config {
	addr := os.Getenv("HTTP_ADDR")
	if addr == "" {
		addr = ":8082"
	}
	core := os.Getenv("CORE_BASE_URL")
	if core == "" {
		core = "http://localhost:8083"
	}
	return Config{
		HTTPAddr:          addr,
		CoreBaseURL:       core,
		DefaultTenantSlug: env("DEFAULT_TENANT_SLUG", "nails-demo"),
		UploadDir:         env("UPLOAD_DIR", "./uploads"),
		GeminiAPIKey:      os.Getenv("GEMINI_API_KEY"),
		GeminiModel:       env("GEMINI_MODEL", gemini.DefaultModel),
		GeminiBaseURL:     os.Getenv("GEMINI_BASE_URL"),
	}
}
func env(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

func NewServer(cfg Config) (http.Handler, error) {
	if cfg.CoreBaseURL == "" {
		return nil, fmt.Errorf("CORE_BASE_URL required")
	}
	core := coreclient.NewHTTPClient(cfg.CoreBaseURL)
	tenant, err := core.GetTenantBySlug(context.Background(), cfg.DefaultTenantSlug)
	if err != nil {
		return nil, fmt.Errorf("resolve default tenant %q: %w", cfg.DefaultTenantSlug, err)
	}
	facade := &application.Facade{Core: core}
	h := &public.Handler{Facade: facade, Tenant: tenant, UploadDir: cfg.UploadDir}
	if cfg.GeminiAPIKey != "" {
		h.Gemini = gemini.NewClient(cfg.GeminiAPIKey, cfg.GeminiModel, cfg.GeminiBaseURL)
		log.Printf("design AI: %s", h.Gemini.Model())
	} else {
		log.Printf("design AI: mock (GEMINI_API_KEY unset)")
	}
	return public.NewRouter(h), nil
}
