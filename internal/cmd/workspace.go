package cmd

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const (
	managedBlockStart = "<!-- agent-terminal:start -->"
	managedBlockEnd   = "<!-- agent-terminal:end -->"
)

// workspaceDir is where side-panel terminals start. Coding agents read
// AGENTS.md or CLAUDE.md from their working directory, so keeping the browser
// rules here limits them to side-panel sessions.
func workspaceDir() string {
	return filepath.Join(dataDir, "workspace")
}

// workspaceFiles maps each file in the workspace to its embedded source.
var workspaceFiles = []struct{ name, source string }{
	{"AGENTS.md", "embed/workspace_agents.md"},
	{"CLAUDE.md", "embed/workspace_claude.md"},
}

// ensureWorkspace creates the workspace and refreshes the managed block in its
// instruction files. Text outside the block belongs to the user and is kept.
func ensureWorkspace() (string, error) {
	dir := workspaceDir()
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", fmt.Errorf("create workspace: %w", err)
	}
	for _, f := range workspaceFiles {
		block, err := embedFs.ReadFile(f.source)
		if err != nil {
			return "", fmt.Errorf("read %s: %w", f.source, err)
		}
		if err := upsertManagedBlock(filepath.Join(dir, f.name), string(block)); err != nil {
			return "", fmt.Errorf("update workspace %s: %w", f.name, err)
		}
	}
	return dir, nil
}

// upsertManagedBlock creates path with block, or replaces the managed block in
// it. A file without a complete block is left alone: the user removed it.
func upsertManagedBlock(path, block string) error {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return os.WriteFile(path, []byte(block), 0644)
	}
	if err != nil {
		return err
	}
	content := string(data)
	before, after, ok := cutManagedBlock(content)
	if !ok {
		return nil
	}
	updated := before + block + after
	if updated == content {
		return nil
	}
	return os.WriteFile(path, []byte(updated), 0644)
}

// cutManagedBlock returns the text around the managed block. The block owns one
// newline after its end marker.
func cutManagedBlock(content string) (before, after string, ok bool) {
	before, rest, found := strings.Cut(content, managedBlockStart)
	if !found {
		return content, "", false
	}
	_, after, found = strings.Cut(rest, managedBlockEnd)
	if !found {
		return content, "", false
	}
	return before, strings.TrimPrefix(after, "\n"), true
}

// legacyHomeFiles are instruction files that older versions wrote to $HOME,
// where they applied to every agent session below it. CLAUDE.md comes first
// because it may be a symlink to AGENTS.md.
func legacyHomeFiles() []string {
	home := os.Getenv("HOME")
	return []string{
		filepath.Join(home, "CLAUDE.md"),
		filepath.Join(home, "AGENTS.md"),
	}
}

// removeLegacyHomeBlocks removes the managed block from legacyHomeFiles and
// deletes a file only when nothing else is left in it. It returns the files it
// changed.
func removeLegacyHomeBlocks() ([]string, error) {
	var changed []string
	for _, path := range legacyHomeFiles() {
		data, err := os.ReadFile(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return changed, err
		}
		before, after, ok := cutManagedBlock(string(data))
		if !ok {
			continue
		}
		if strings.TrimSpace(before) == "" {
			// Older versions added a blank line between the block and user text.
			before, after = "", strings.TrimLeft(after, "\n")
		}
		remaining := before + after
		if strings.TrimSpace(remaining) == "" {
			err = os.Remove(path)
		} else {
			err = os.WriteFile(path, []byte(remaining), 0644)
		}
		if err != nil {
			return changed, err
		}
		changed = append(changed, path)
	}
	return changed, nil
}

// fixWorkspace prepares the workspace and cleans up after older versions.
func fixWorkspace() []DoctorCheck {
	var checks []DoctorCheck

	workspace := DoctorCheck{ID: "workspace", Label: "Side-panel workspace", Status: "ok"}
	if dir, err := ensureWorkspace(); err != nil {
		workspace.Status = "error"
		workspace.Detail = err.Error()
		workspace.FixHint = "Check permissions on " + dataDir
	} else {
		workspace.Detail = dir
	}
	checks = append(checks, workspace)

	changed, err := removeLegacyHomeBlocks()
	if len(changed) > 0 {
		checks = append(checks, DoctorCheck{
			ID:     "legacyHomeRules",
			Label:  "Old browser rules in home folder",
			Status: "ok",
			Detail: "Removed from " + strings.Join(changed, ", "),
		})
	}
	if err != nil {
		checks = append(checks, DoctorCheck{
			ID:      "legacyHomeRules",
			Label:   "Old browser rules in home folder",
			Status:  "warn",
			Detail:  err.Error(),
			FixHint: "Remove the text between the agent-terminal:start and agent-terminal:end markers",
		})
	}
	return checks
}

// checkWorkspace reports the same state as fixWorkspace without writing.
func checkWorkspace() []DoctorCheck {
	var checks []DoctorCheck

	workspace := DoctorCheck{
		ID:     "workspace",
		Label:  "Side-panel workspace",
		Status: "ok",
		Detail: workspaceDir(),
	}
	if _, err := os.Stat(workspaceDir()); err != nil {
		workspace.Status = "info"
		workspace.Detail = "Created when the first side-panel terminal opens"
	}
	checks = append(checks, workspace)

	for _, path := range legacyHomeFiles() {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		if _, _, ok := cutManagedBlock(string(data)); ok {
			checks = append(checks, DoctorCheck{
				ID:      "legacyHomeRules",
				Label:   "Old browser rules in home folder",
				Status:  "warn",
				Detail:  path + " still applies them to agents outside the side panel",
				FixHint: "Run: agent-terminal doctor --fix",
			})
		}
	}
	return checks
}
