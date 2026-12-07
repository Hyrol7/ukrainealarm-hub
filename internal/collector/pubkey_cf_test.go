package collector

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPublicKeyCloudflareChallenge(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Server", "cloudflare")
		w.Header().Set("Cf-Mitigated", "challenge")
		w.WriteHeader(http.StatusForbidden)
		w.Write([]byte("<title>Just a moment...</title>"))
	}))
	defer srv.Close()
	_, _, err := NewUpstream(srv.URL, "t").PublicKey(context.Background())
	if err == nil || !strings.Contains(err.Error(), "Cloudflare challenge") || !strings.Contains(err.Error(), "PUBKEY_FILE") {
		t.Fatalf("очікували підказку про Cloudflare, отримали %v", err)
	}

	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer plain.Close()
	_, _, err = NewUpstream(plain.URL, "t").PublicKey(context.Background())
	if err == nil || strings.Contains(err.Error(), "Cloudflare") {
		t.Fatalf("звичайний 403 не має згадувати Cloudflare: %v", err)
	}
}
