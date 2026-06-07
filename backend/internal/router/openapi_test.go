package router

import (
	"os"
	"path/filepath"
	"testing"

	"gopkg.in/yaml.v3"
)

type openAPIDocument struct {
	Paths map[string]map[string]any `yaml:"paths"`
}

func TestOpenAPIDocCoversModernRoutes(t *testing.T) {
	path := filepath.Join("..", "..", "..", "docs", "api", "openapi.yaml")
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	var doc openAPIDocument
	if err := yaml.Unmarshal(content, &doc); err != nil {
		t.Fatalf("openapi yaml is invalid: %v", err)
	}

	required := map[string][]string{
		"/healthz":               {"get"},
		"/readyz":                {"get"},
		"/api/auth/login":        {"post"},
		"/api/auth/logout":       {"post"},
		"/api/me":                {"get"},
		"/api/users":             {"get", "post"},
		"/api/users/{id}":        {"get", "delete"},
		"/api/profile/password":  {"post"},
		"/api/job-groups":        {"get", "post"},
		"/api/job-groups/{id}":   {"get", "delete"},
		"/api/jobs":              {"get", "post"},
		"/api/jobs/next-trigger-times": {"get"},
		"/api/jobs/{id}":         {"get", "delete"},
		"/api/jobs/{id}/glue":    {"get", "post"},
		"/api/jobs/{id}/glue/history": {"get"},
		"/api/jobs/{id}/start":   {"post"},
		"/api/jobs/{id}/stop":    {"post"},
		"/api/jobs/{id}/trigger": {"post"},
		"/api/logs":              {"get"},
		"/api/logs/{id}":         {"get"},
		"/api/logs/{id}/kill":    {"post"},
		"/api/logs/{id}/rolling": {"get"},
		"/api/logs/{id}/stream":  {"get"},
		"/api/reports":           {"get"},
		"/api/executor/registry": {"post"},
		"/api/executor/callback": {"post"},
		"/api/executor/beat":     {"post"},
		"/idleBeat":              {"post"},
		"/run":                   {"post"},
		"/kill":                  {"post"},
		"/log":                   {"post"},
	}

	for route, methods := range required {
		operations, ok := doc.Paths[route]
		if !ok {
			t.Fatalf("openapi missing path %s", route)
		}
		for _, method := range methods {
			if _, ok := operations[method]; !ok {
				t.Fatalf("openapi missing %s %s", method, route)
			}
		}
	}
}
