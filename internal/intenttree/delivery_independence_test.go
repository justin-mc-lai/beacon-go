package intenttree

import (
	"os"
	"strings"
	"testing"

	"beacon-go/internal/core"
)

func TestNormalizeIndependenceNeverOverclaims(t *testing.T) {
	for _, tc := range []struct {
		in, want, code string
	}{
		{"", IndependenceDeclared, ""},
		{"declared", IndependenceDeclared, ""},
		{" Declared ", IndependenceDeclared, ""},
		{"attested", IndependenceAttested, ""},
		{"trust_me", "", "delivery_independence_invalid"},
		{"independent", "", "delivery_independence_invalid"},
	} {
		got, err := NormalizeIndependence(tc.in)
		if tc.code == "" {
			if err != nil || got != tc.want {
				t.Fatalf("NormalizeIndependence(%q) = %q, %v; want %q", tc.in, got, err, tc.want)
			}
			continue
		}
		if err == nil {
			t.Fatalf("NormalizeIndependence(%q) accepted", tc.in)
		}
		if code, _ := core.ReasonCodeOf(err); code != tc.code {
			t.Fatalf("NormalizeIndependence(%q) code = %s, want %s", tc.in, code, tc.code)
		}
	}
}

func TestReceiptIndependenceReadsCommittedEvidence(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/delivery.txt"
	body := "# header\n\ndelivery_receipt: {\"schema\":\"beacon-delivery.v1\"}\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := ReceiptIndependence(path)
	if err != nil || got != IndependenceDeclared {
		t.Fatalf("absent field = %q, %v; want declared", got, err)
	}
	if err := os.WriteFile(path, []byte("delivery_receipt: {\"independence\":\"attested\"}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := ReceiptIndependence(path); err != nil || got != IndependenceAttested {
		t.Fatalf("attested = %q, %v", got, err)
	}
	if err := os.WriteFile(path, []byte("no receipt here\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ReceiptIndependence(path); err == nil || !strings.Contains(err.Error(), "delivery_receipt_missing") {
		t.Fatalf("missing receipt: %v", err)
	}
}
