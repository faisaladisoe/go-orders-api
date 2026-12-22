package httpserver

import (
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func TestChain(t *testing.T) {
	var got []string
	middleware := func(name string) Middleware {
		return func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				got = append(got, name+":before")
				defer func() {
					got = append(got, name+":after")
				}()
				next.ServeHTTP(w, r)
			})
		}
	}

	handler := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		got = append(got, "handler")
	})
	chained := Chain(handler, middleware("first"), middleware("second"))
	chained.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))

	want := []string{
		"first:before",
		"second:before",
		"handler",
		"second:after",
		"first:after",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("middleware order = %v, want %v", got, want)
	}
}

func TestRequestID(t *testing.T) {
	tests := []struct {
		name        string
		requestID   string
		wantRequest string
	}{
		{
			name:        "preserves existing request ID",
			requestID:   "client-request-123",
			wantRequest: "client-request-123",
		},
		{
			name: "generates request ID when missing",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			if tt.requestID != "" {
				req.Header.Set("X-Request-ID", tt.requestID)
			}
			rec := httptest.NewRecorder()
			var contextID string

			handler := RequestID()(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				contextID = RequestIDFromContext(r.Context())
			}))
			handler.ServeHTTP(rec, req)

			gotID := rec.Header().Get("X-Request-ID")
			if gotID == "" {
				t.Fatal("response is missing X-Request-ID")
			}
			if tt.wantRequest != "" && gotID != tt.wantRequest {
				t.Errorf("X-Request-ID = %q, want %q", gotID, tt.wantRequest)
			}
			if contextID != gotID {
				t.Errorf("request context ID = %q, want %q", contextID, gotID)
			}
			if tt.requestID == "" && gotID != "req-fallback" {
				decoded, err := hex.DecodeString(gotID)
				if err != nil {
					t.Errorf("generated request ID %q is not hexadecimal: %v", gotID, err)
				}
				if len(decoded) != 8 {
					t.Errorf("generated request ID has %d bytes, want 8", len(decoded))
				}
			}
		})
	}
}

func TestRecover(t *testing.T) {
	var logs strings.Builder
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)

	handler := Recover(logger)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("test panic")
	}))
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
		t.Errorf("Content-Type = %q, want application/json; charset=utf-8", got)
	}

	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response body: %v", err)
	}
	if got := body["error"]; got != "internal server error" {
		t.Errorf("error = %q, want %q", got, "internal server error")
	}
	if !strings.Contains(logs.String(), "test panic") {
		t.Errorf("recovery log %q does not contain panic value", logs.String())
	}
}

func TestAccessLog(t *testing.T) {
	var logs strings.Builder
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("X-Request-ID", "request-123")

	handler := Chain(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte("hello"))
	}), RequestID(), AccessLog(logger))
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusCreated)
	}
	for _, want := range []string{
		"request_id=request-123",
		"method=GET",
		"status=201",
		"bytes=5",
	} {
		if !strings.Contains(logs.String(), want) {
			t.Errorf("access log %q does not contain %q", logs.String(), want)
		}
	}
}

func TestWriteJSON(t *testing.T) {
	rec := httptest.NewRecorder()
	WriteJSON(rec, http.StatusAccepted, map[string]string{"status": "queued"})

	if rec.Code != http.StatusAccepted {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusAccepted)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
		t.Errorf("Content-Type = %q, want application/json; charset=utf-8", got)
	}

	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response body: %v", err)
	}
	if got := body["status"]; got != "queued" {
		t.Errorf("status field = %q, want queued", got)
	}
}
