package webhook

import (
	"testing"
	"time"
)

func TestVerifyAcceptsAFreshLegitimateSignature(t *testing.T) {
	secret := []byte("super-secret")
	payload := []byte(`{"id":"evt_1","payload":"hello"}`)
	now := time.Unix(1_800_000_000, 0)

	header := Sign(secret, payload, now)
	if got := Verify(header, secret, payload, now); got != Accepted {
		t.Fatalf("got %s, want Accepted", got)
	}
}

func TestVerifyRejectsAWrongSecret(t *testing.T) {
	secret := []byte("super-secret")
	wrong := []byte("wrong-secret")
	payload := []byte(`{"id":"evt_1"}`)
	now := time.Unix(1_800_000_000, 0)

	header := Sign(wrong, payload, now)
	if got := Verify(header, secret, payload, now); got != BadSignature {
		t.Fatalf("got %s, want BadSignature", got)
	}
}

func TestVerifyRejectsATamperedPayloadWithTheOriginalSignature(t *testing.T) {
	secret := []byte("super-secret")
	now := time.Unix(1_800_000_000, 0)
	header := Sign(secret, []byte(`{"id":"evt_1","amount":100}`), now)

	if got := Verify(header, secret, []byte(`{"id":"evt_1","amount":100000}`), now); got != BadSignature {
		t.Fatalf("got %s, want BadSignature", got)
	}
}

func TestVerifyRejectsASignatureOlderThanTolerance(t *testing.T) {
	secret := []byte("super-secret")
	payload := []byte(`{"id":"evt_1"}`)
	signedAt := time.Unix(1_800_000_000, 0)
	now := signedAt.Add(Tolerance + time.Second)

	header := Sign(secret, payload, signedAt)
	if got := Verify(header, secret, payload, now); got != OutsideTolerance {
		t.Fatalf("got %s, want OutsideTolerance", got)
	}
}

func TestVerifyRejectsASignatureFromTheFuture(t *testing.T) {
	secret := []byte("super-secret")
	payload := []byte(`{"id":"evt_1"}`)
	now := time.Unix(1_800_000_000, 0)
	signedAt := now.Add(Tolerance + time.Second)

	header := Sign(secret, payload, signedAt)
	if got := Verify(header, secret, payload, now); got != OutsideTolerance {
		t.Fatalf("got %s, want OutsideTolerance", got)
	}
}

func TestVerifyAcceptsExactlyAtTheToleranceBoundary(t *testing.T) {
	secret := []byte("super-secret")
	payload := []byte(`{"id":"evt_1"}`)
	signedAt := time.Unix(1_800_000_000, 0)
	now := signedAt.Add(Tolerance)

	header := Sign(secret, payload, signedAt)
	if got := Verify(header, secret, payload, now); got != Accepted {
		t.Fatalf("got %s, want Accepted", got)
	}
}

func TestVerifyRejectsAMalformedHeader(t *testing.T) {
	secret := []byte("super-secret")
	payload := []byte(`{"id":"evt_1"}`)
	now := time.Unix(1_800_000_000, 0)

	cases := []string{"", "garbage", "t=notanumber,v1=abc", "v1=abc", "t=1800000000"}
	for _, header := range cases {
		if got := Verify(header, secret, payload, now); got != MalformedHeader {
			t.Fatalf("header %q: got %s, want MalformedHeader", header, got)
		}
	}
}
