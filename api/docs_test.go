package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRegisterDocs(t *testing.T) {
	mux := http.NewServeMux()
	RegisterDocs(mux)

	tests := []struct {
		name         string
		path         string
		remoteAddr   string
		status       int
		contentType  string
		bodyContains string
	}{
		{
			name:         "spec from IPv4 loopback",
			path:         "/openapi.yaml",
			remoteAddr:   "127.0.0.1:12345",
			status:       http.StatusOK,
			contentType:  "application/yaml",
			bodyContains: "openapi: 3.2.1",
		},
		{
			name:         "docs from IPv6 loopback",
			path:         "/docs",
			remoteAddr:   "[::1]:12345",
			status:       http.StatusOK,
			contentType:  "text/html; charset=utf-8",
			bodyContains: `url: "/openapi.yaml"`,
		},
		{
			name:       "spec from remote address",
			path:       "/openapi.yaml",
			remoteAddr: "192.0.2.1:12345",
			status:     http.StatusNotFound,
		},
		{
			name:       "docs from remote address",
			path:       "/docs",
			remoteAddr: "192.0.2.1:12345",
			status:     http.StatusNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodGet, tt.path, nil)
			request.RemoteAddr = tt.remoteAddr
			mux.ServeHTTP(recorder, request)

			if recorder.Code != tt.status {
				t.Fatalf("status = %d, want %d", recorder.Code, tt.status)
			}
			if tt.contentType == "" {
				return
			}
			if got := recorder.Header().Get("Content-Type"); got != tt.contentType {
				t.Fatalf("Content-Type = %q, want %q", got, tt.contentType)
			}
			if !strings.Contains(recorder.Body.String(), tt.bodyContains) {
				t.Fatalf("response body does not contain %q", tt.bodyContains)
			}
		})
	}
}
