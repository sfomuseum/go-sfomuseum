package allmaps

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestFetchURLDoesNotCacheErrors(t *testing.T) {

	var calls int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt32(&calls, 1)

		if n == 1 {
			w.WriteHeader(http.StatusInternalServerError)
			w.Write([]byte("server error"))
			return
		}

		w.WriteHeader(http.StatusOK)
		w.Write([]byte("ok-body"))
	}))
	defer srv.Close()

	_, err := fetchURL(srv.URL)

	if err == nil {
		t.Fatalf("Expected error on 500 response, got nil")
	}

	body, err := fetchURL(srv.URL)

	if err != nil {
		t.Fatalf("Expected second request to succeed, got %v", err)
	}

	if string(body) != "ok-body" {
		t.Fatalf("Unexpected body %q", string(body))
	}

	// Third call should hit the cache and not issue another HTTP request.
	cached, err := fetchURL(srv.URL)

	if err != nil {
		t.Fatalf("Expected cached request to succeed, got %v", err)
	}

	if string(cached) != "ok-body" {
		t.Fatalf("Unexpected cached body %q", string(cached))
	}

	if atomic.LoadInt32(&calls) != 2 {
		t.Fatalf("Expected 2 HTTP requests, got %d", atomic.LoadInt32(&calls))
	}
}
