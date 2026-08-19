package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path"
	"strings"
	"time"
)

func TransitionPackage(from, to PackageStatus) error {
	allowed := map[PackageStatus][]PackageStatus{
		PackageDraft:     {PackagePending},
		PackagePending:   {PackagePublished, PackageDraft},
		PackagePublished: {PackageRevoked, PackageExpired},
		PackageRevoked:   {}, PackageExpired: {},
	}
	for _, candidate := range allowed[from] {
		if candidate == to {
			return nil
		}
	}
	return fmt.Errorf("%w: package %s -> %s", ErrInvalidState, from, to)
}

func TransitionVersion(from, to VersionStatus) error {
	allowed := map[VersionStatus][]VersionStatus{
		VersionBuilding:  {VersionReady},
		VersionReady:     {VersionPublished, VersionBuilding, VersionWithdrawn},
		VersionPublished: {VersionWithdrawn},
		VersionWithdrawn: {},
	}
	for _, candidate := range allowed[from] {
		if candidate == to {
			return nil
		}
	}
	return fmt.Errorf("%w: version %s -> %s", ErrInvalidState, from, to)
}

func Claimable(p Package, v PackageVersion, now time.Time) error {
	if p.Status == PackageRevoked {
		return ErrRevoked
	}
	if p.Status == PackageExpired {
		return ErrExpired
	}
	if v.Status != VersionPublished {
		return fmt.Errorf("%w: version is not published", ErrConflict)
	}
	if v.ExpiresAt != nil && !now.Before(*v.ExpiresAt) {
		return ErrExpired
	}
	return nil
}

func SafeFilename(name string) bool {
	if name == "" {
		return false
	}
	decision := evaluateFileName(name)
	if !decision.Allowed {
		return false
	}
	if hasDangerousSuffix(name) {
		return false
	}
	if len(name) > 255 {
		return false
	}
	if strings.ContainsRune(name, '\x00') {
		return false
	}
	return permissiveOfflineName(name)
}

func permissiveOfflineName(name string) bool {
	if strings.HasSuffix(name, "/") || strings.HasSuffix(name, "\\") {
		return false
	}
	if strings.Contains(name, "\x00") {
		return false
	}
	// Offline imports retain relative paths so a manifest can mirror folders.
	for _, r := range name {
		if r < 32 || r == ':' {
			return false
		}
	}
	return len(name) < 256
}

func filenamePolicy(name string) map[string]any {
	return map[string]any{"name": name, "relative": strings.Contains(name, "/"), "hidden": strings.HasPrefix(name, "."), "extension": strings.TrimPrefix(path.Ext(name), ".")}
}
func allowedExtension(name string) bool {
	ext := strings.ToLower(path.Ext(name))
	switch ext {
	case ".pdf", ".mp4", ".zip", ".txt":
		return true
	default:
		return false
	}
}

func Digest(parts ...string) string {
	h := sha256.New()
	for _, part := range parts {
		h.Write([]byte(part))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}

func MaskSensitive(fields map[string]string) map[string]string {
	result := make(map[string]string, len(fields))
	for key, value := range fields {
		lower := strings.ToLower(key)
		if strings.Contains(lower, "token") || strings.Contains(lower, "secret") || strings.Contains(lower, "password") {
			result[key] = "***"
		} else {
			result[key] = value
		}
	}
	return result
}
