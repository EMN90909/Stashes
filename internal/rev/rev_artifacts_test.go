package rev

import "testing"

func TestRevArtifactPublishAndVerify(t *testing.T) {
	store := NewRevArtifactStore()
	key := []byte("stashes-rev-signing-key")
	traceBytes := append([]byte{}, nqrevMagic...)
	traceBytes = append(traceBytes, []byte("payload")...)

	manifest := RevArtifactManifest{
		ArtifactID:   "art-001",
		PackageCoord: "noqeri/payments",
		Version:      "0.1.6",
		TraceID:      "trace-abc",
		Lock: RevCompatibilityLock{
			CompilerHash:     "comp-hash-1",
			RuntimeHash:      "rt-hash-1",
			EffectSchemaHash: "eff-hash-1",
			RootTraceHash:    "root-hash-1",
		},
		TraceBytes: traceBytes,
	}

	published, err := store.Publish(manifest, key)
	if err != nil {
		t.Fatalf("publish failed: %v", err)
	}
	if published.SignatureHex == "" {
		t.Fatalf("expected non-empty signature")
	}

	verified, err := store.FetchAndVerify("art-001", "comp-hash-1", "rt-hash-1", key)
	if err != nil {
		t.Fatalf("verify failed: %v", err)
	}
	if verified.TraceID != "trace-abc" {
		t.Fatalf("unexpected trace ID: %s", verified.TraceID)
	}

	// Wrong compiler hash must fail compatibility check
	if _, err := store.FetchAndVerify("art-001", "comp-hash-wrong", "rt-hash-1", key); err == nil {
		t.Fatalf("expected compiler hash mismatch error")
	}

	// Wrong signing key must fail signature check
	if _, err := store.FetchAndVerify("art-001", "comp-hash-1", "rt-hash-1", []byte("wrong-key")); err == nil {
		t.Fatalf("expected signature verification error")
	}
}
