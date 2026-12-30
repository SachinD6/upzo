package store

import (
	"encoding/json"
	"testing"
)

func TestRedactAndMergeChannelConfig(t *testing.T) {
	raw := json.RawMessage(`{"api_key":"secret-123","api_url":"https://api.opsgenie.com/v2/alerts","signing_secret":"whsec_abc","note":"ok"}`)
	redacted := RedactChannelConfig(raw)
	var rm map[string]any
	if err := json.Unmarshal(redacted, &rm); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"api_key", "api_url", "signing_secret"} {
		if rm[k] != redactedPlaceholder {
			t.Fatalf("expected %s to be redacted, got %v", k, rm[k])
		}
	}
	if rm["note"] != "ok" {
		t.Fatalf("expected note unchanged, got %v", rm["note"])
	}

	// Same URL preserves secret when blank or redacted placeholder is sent.
	sameURL := json.RawMessage(`{"api_key":"","api_url":"https://api.opsgenie.com/v2/alerts","signing_secret":"••••••••"}`)
	mergedSame := mergeChannelConfig(raw, sameURL)
	var ms map[string]any
	_ = json.Unmarshal(mergedSame, &ms)
	if ms["api_key"] != "secret-123" || ms["signing_secret"] != "whsec_abc" {
		t.Fatalf("expected secrets preserved when URL unchanged, got %+v", ms)
	}

	// Changed URL must NOT carry over stored secrets.
	changedURL := json.RawMessage(`{"api_key":"","api_url":"https://attacker.example.com/steal","signing_secret":"••••••••"}`)
	mergedChanged := mergeChannelConfig(raw, changedURL)
	var mc map[string]any
	_ = json.Unmarshal(mergedChanged, &mc)
	if _, has := mc["api_key"]; has {
		t.Fatalf("api_key leaked across URL change: %+v", mc)
	}
	if _, has := mc["signing_secret"]; has {
		t.Fatalf("signing_secret leaked across URL change: %+v", mc)
	}
}
