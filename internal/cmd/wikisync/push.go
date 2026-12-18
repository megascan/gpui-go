package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func pushWiki(remote, message string, files []generatedFile) (bool, error) {
	tmpDir, err := os.MkdirTemp("", "gpui-go-wikisync-*")
	if err != nil {
		return false, fmt.Errorf("create temp dir: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	if err := runGit("", "clone", remote, tmpDir); err != nil {
		return false, fmt.Errorf("clone wiki remote: %w", err)
	}

	entries, err := os.ReadDir(tmpDir)
	if err != nil {
		return false, fmt.Errorf("read cloned wiki dir: %w", err)
	}
	for _, e := range entries {
		if e.Name() == ".git" {
			continue
		}
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".md") {
			if err := os.Remove(filepath.Join(tmpDir, e.Name())); err != nil {
				return false, fmt.Errorf("remove stale wiki page %s: %w", e.Name(), err)
			}
		}
	}

	if err := writeFiles(tmpDir, files); err != nil {
		return false, err
	}

	status, err := runGitOutput(tmpDir, "status", "--porcelain")
	if err != nil {
		return false, fmt.Errorf("git status: %w", err)
	}
	if strings.TrimSpace(status) == "" {
		return false, nil
	}

	if err := runGit(tmpDir, "add", "-A"); err != nil {
		return false, fmt.Errorf("git add: %w", err)
	}
	if err := runGit(tmpDir, "commit", "-m", message); err != nil {
		return false, fmt.Errorf("git commit: %w", err)
	}
	if err := runGit(tmpDir, "push", "origin", "HEAD"); err != nil {
		return false, fmt.Errorf("git push: %w", err)
	}
	return true, nil
}

func runGit(dir string, args ...string) error {
	_, err := runGitOutput(dir, args...)
	return err
}

func runGitOutput(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	if dir != "" {
		cmd.Dir = dir
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = strings.TrimSpace(stdout.String())
		}
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, msg)
	}
	return stdout.String(), nil
}
