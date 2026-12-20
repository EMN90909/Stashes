package rev

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
)

var nqrevMagic = []byte{'N', 'Q', 'R', 'E', 'V', 0x01, 0x00, 0x00}

type RevCompatibilityLock struct {
	CompilerHash     string `json:"compiler_hash"`
	RuntimeHash      string `json:"runtime_hash"`
	EffectSchemaHash string `json:"effect_schema_hash"`
	RootTraceHash    string `json:"root_trace_hash"`
}

type RevArtifactManifest struct {
	ArtifactID   string               `json:"artifact_id"`
	PackageCoord string               `json:"package_coord"`
	Version      string               `json:"version"`
	TraceID      string               `json:"trace_id"`
	Lock         RevCompatibilityLock `json:"lock"`
	SignatureHex string               `json:"signature_hex"`
	TraceBytes   []byte               `json:"trace_bytes"`
}

type RevArtifactStore struct {
	mu        sync.RWMutex
	artifacts map[string]RevArtifactManifest
}

func NewRevArtifactStore() *RevArtifactStore {
	return &RevArtifactStore{
		artifacts: make(map[string]RevArtifactManifest),
	}
}

func signRevArtifact(m RevArtifactManifest, signingKey []byte) string {
	mac := hmac.New(sha256.New, signingKey)
	mac.Write([]byte(m.ArtifactID + "|" + m.PackageCoord + "|" + m.Version + "|" + m.TraceID + "|" + m.Lock.RootTraceHash + "|" + m.Lock.EffectSchemaHash))
	mac.Write(m.TraceBytes)
	return hex.EncodeToString(mac.Sum(nil))
}

func (s *RevArtifactStore) Publish(m RevArtifactManifest, signingKey []byte) (RevArtifactManifest, error) {
	if m.ArtifactID == "" || m.PackageCoord == "" || m.TraceID == "" {
		return RevArtifactManifest{}, errors.New("missing required REV artifact metadata")
	}
	if len(m.TraceBytes) < len(nqrevMagic) || !bytes.Equal(m.TraceBytes[:len(nqrevMagic)], nqrevMagic) {
		return RevArtifactManifest{}, errors.New("invalid .nqrev binary magic header")
	}
	m.SignatureHex = signRevArtifact(m, signingKey)

	s.mu.Lock()
	defer s.mu.Unlock()
	s.artifacts[m.ArtifactID] = m
	return m, nil
}

func (s *RevArtifactStore) FetchAndVerify(
	artifactID string,
	expectedCompilerHash string,
	expectedRuntimeHash string,
	signingKey []byte,
) (RevArtifactManifest, error) {
	s.mu.RLock()
	m, ok := s.artifacts[artifactID]
	s.mu.RUnlock()
	if !ok {
		return RevArtifactManifest{}, fmt.Errorf("REV artifact %q not found", artifactID)
	}
	expectedSig := signRevArtifact(m, signingKey)
	if !hmac.Equal([]byte(m.SignatureHex), []byte(expectedSig)) {
		return RevArtifactManifest{}, errors.New("REV artifact signature verification failed")
	}
	if expectedCompilerHash != "" && m.Lock.CompilerHash != expectedCompilerHash {
		return RevArtifactManifest{}, fmt.Errorf("REV compiler hash mismatch: expected %s, got %s", expectedCompilerHash, m.Lock.CompilerHash)
	}
	if expectedRuntimeHash != "" && m.Lock.RuntimeHash != expectedRuntimeHash {
		return RevArtifactManifest{}, fmt.Errorf("REV runtime hash mismatch: expected %s, got %s", expectedRuntimeHash, m.Lock.RuntimeHash)
	}
	return m, nil
}
