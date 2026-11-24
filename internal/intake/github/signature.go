package github

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
)

// VerifySignature checks X-Hub-Signature-256 against the raw body and webhook secret.
// Header form: "sha256=<hex>".
func VerifySignature(secret string, body []byte, header string) error {
	if secret == "" {
		return fmt.Errorf("webhook secret not configured")
	}
	header = strings.TrimSpace(header)
	if !strings.HasPrefix(header, "sha256=") {
		return fmt.Errorf("missing or invalid X-Hub-Signature-256")
	}
	wantHex := strings.TrimPrefix(header, "sha256=")
	want, err := hex.DecodeString(wantHex)
	if err != nil {
		return fmt.Errorf("invalid signature encoding")
	}
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(body)
	got := mac.Sum(nil)
	if !hmac.Equal(got, want) {
		return fmt.Errorf("signature mismatch")
	}
	return nil
}

// SignBody produces the X-Hub-Signature-256 value for tests/fixtures.
func SignBody(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}
