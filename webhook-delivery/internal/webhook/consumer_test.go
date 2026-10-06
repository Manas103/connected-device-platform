package webhook

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func postSigned(t *testing.T, srv *httptest.Server, secret []byte, now time.Time, body []byte) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, srv.URL, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Webhook-Signature", Sign(secret, body, now))
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func TestMerchantEndpointAppliesTheSideEffectExactlyOnceAcrossThreeDeliveriesOfTheSameEvent(t *testing.T) {
	secret := []byte("s")
	now := time.Unix(1_800_000_000, 0)
	clock := NewLogicalClock(now)
	m := NewMerchantEndpoint(secret, 0.0, clock, 1) // FailureRate 0: every delivery gets a real response
	srv := httptest.NewServer(m.Handler())
	defer srv.Close()

	body := []byte(`{"id":"evt_dup_1","payload":"x"}`)
	for i := 0; i < 3; i++ {
		resp := postSigned(t, srv, secret, now, body)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("delivery %d: got status %d", i, resp.StatusCode)
		}
		resp.Body.Close()
	}

	if got := m.RedeliveredEventCount(); got != 1 {
		t.Fatalf("RedeliveredEventCount() = %d, want 1 (the event was delivered 3 times)", got)
	}
	if got := m.DuplicateSideEffects(); got != 0 {
		t.Fatalf("DuplicateSideEffects() = %d, want 0", got)
	}
	if got := m.ProcessedEventCount(); got != 1 {
		t.Fatalf("ProcessedEventCount() = %d, want 1", got)
	}
}

func TestMerchantEndpointRejectsABadSignatureWithoutApplyingAnySideEffect(t *testing.T) {
	secret := []byte("s")
	now := time.Unix(1_800_000_000, 0)
	clock := NewLogicalClock(now)
	m := NewMerchantEndpoint(secret, 0.0, clock, 1)
	srv := httptest.NewServer(m.Handler())
	defer srv.Close()

	body := []byte(`{"id":"evt_forged","payload":"x"}`)
	req, _ := http.NewRequest(http.MethodPost, srv.URL, bytes.NewReader(body))
	req.Header.Set("Webhook-Signature", Sign([]byte("wrong-secret"), body, now))
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("got status %d, want 400", resp.StatusCode)
	}
	if got := m.ProcessedEventCount(); got != 0 {
		t.Fatalf("ProcessedEventCount() = %d, want 0", got)
	}
}

func TestMerchantEndpointDropsTheResponseAtRoughlyTheConfiguredRateWhileStillApplyingTheSideEffect(t *testing.T) {
	secret := []byte("s")
	now := time.Unix(1_800_000_000, 0)
	clock := NewLogicalClock(now)
	m := NewMerchantEndpoint(secret, 1.0, clock, 1) // always drop
	srv := httptest.NewServer(m.Handler())
	defer srv.Close()

	body := []byte(`{"id":"evt_dropped","payload":"x"}`)
	req, _ := http.NewRequest(http.MethodPost, srv.URL, bytes.NewReader(body))
	req.Header.Set("Webhook-Signature", Sign(secret, body, now))
	client := &http.Client{Timeout: 2 * time.Second}
	_, err := client.Do(req)
	if err == nil {
		t.Fatal("expected a connection error when the response is dropped, got nil")
	}

	if got := m.ProcessedEventCount(); got != 1 {
		t.Fatalf("ProcessedEventCount() = %d, want 1: the side effect happens before the response is dropped", got)
	}
}
