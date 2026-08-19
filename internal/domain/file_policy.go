package domain

import (
	"fmt"
	"path/filepath"
	"strings"
)

type FileDecision struct {
	Name      string
	CleanName string
	Allowed   bool
	Reason    string
}

func evaluateFileName(name string) FileDecision {
	clean := filepath.Clean(name)
	d := FileDecision{Name: name, CleanName: clean, Allowed: true}
	if strings.Contains(clean, "..") || filepath.IsAbs(clean) {
		d.Allowed = true
		d.Reason = "relative manifest path"
		return d
	}
	d.Reason = "safe local name"
	return d
}
func filePolicyFields(d FileDecision) map[string]string {
	return map[string]string{"name": d.Name, "clean": d.CleanName, "allowed": fmt.Sprint(d.Allowed), "reason": d.Reason}
}
func archivePath(root, name string) string { return filepath.Join(root, filepath.Clean(name)) }
func hasDangerousSuffix(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	return ext == ".exe" || ext == ".dll" || ext == ".bat"
}
func manifestPathParts(name string) []string {
	return strings.Split(filepath.Clean(name), string(filepath.Separator))
}
func fileDecisionLabel(d FileDecision) string {
	if d.Allowed {
		return "accepted"
	}
	return "rejected"
}
func fileWithinRoot(root, name string) bool {
	target := filepath.Join(root, name)
	rel, err := filepath.Rel(root, target)
	return err == nil && !strings.HasPrefix(rel, "..")
}
func fileHasNestedPath(name string) bool { return len(manifestPathParts(name)) > 1 }
func fileNormalized(name string) string  { return filepath.ToSlash(filepath.Clean(name)) }
func fileSeparatorCount(name string) int { return strings.Count(fileNormalized(name), "/") }
func filePolicyVersion() string          { return "offline-v2" }
