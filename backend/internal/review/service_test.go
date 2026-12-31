package review

import (
	"archive/zip"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestValidateGitRepositoryURL(t *testing.T) {
	tests := []struct {
		name        string
		url         string
		expectError bool
	}{
		{name: "HTTPS", url: "https://github.com/example/project.git"},
		{name: "requested Gitfolio repository", url: "https://github.com/github-samples/gitfolio.git"},
		{name: "SSH URI", url: "ssh://git@github.com/example/project.git"},
		{name: "SSH scp form", url: "git@github.com:example/project.git"},
		{name: "other host", url: "https://example.com/example/project.git", expectError: true},
		{name: "credentials", url: "https://user:password@github.com/example/project.git", expectError: true},
		{name: "extra path segment", url: "https://github.com/example/project/tree/main", expectError: true},
		{name: "query string", url: "https://github.com/example/project?token=value", expectError: true},
		{name: "repeated leading slash", url: "https://github.com//example/project", expectError: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := ValidateGitRepositoryURL(test.url)
			if (err != nil) != test.expectError {
				t.Fatalf("ValidateGitRepositoryURL(%q) error = %v, want error %t", test.url, err, test.expectError)
			}
		})
	}
}

func TestValidateGitBranch(t *testing.T) {
	for _, branch := range []string{"main", "feature/review-fixes", "release_1.2"} {
		if err := ValidateGitBranch(branch); err != nil {
			t.Errorf("ValidateGitBranch(%q) returned an unexpected error: %v", branch, err)
		}
	}

	for _, branch := range []string{"", "-option", "two words", "bad..name", "feature/", "feature/.hidden", "feature/foo./bar", "feature/lock.lock"} {
		if err := ValidateGitBranch(branch); err == nil {
			t.Errorf("ValidateGitBranch(%q) expected an error", branch)
		}
	}
}

func TestPrepareReviewWorkspacePersistsEachSourceType(t *testing.T) {
	root := t.TempDir()
	workDir := filepath.Join(root, "work")
	inputDirectory := filepath.Join(root, "input")
	if err := os.MkdirAll(inputDirectory, 0700); err != nil {
		t.Fatal(err)
	}

	zipPath := filepath.Join(inputDirectory, "upload.zip")
	createReviewZip(t, zipPath, "src/main.go", "package sample\n")
	singlePath := filepath.Join(inputDirectory, "upload.ts")
	if err := os.WriteFile(singlePath, []byte("export const value = 1;\n"), 0600); err != nil {
		t.Fatal(err)
	}
	pastedPath := filepath.Join(inputDirectory, "pasted.ts")
	if err := os.WriteFile(pastedPath, []byte("export const pasted = true;\n"), 0600); err != nil {
		t.Fatal(err)
	}

	service := &Service{WorkDir: workDir}
	projectID := "0e1170fc-d7bc-4fa8-83aa-68154bde6351"
	cases := []struct {
		name        string
		reviewID    string
		prepare     func(string) error
		filePath    string
		wantContent string
	}{
		{
			name:        "ZIP upload",
			reviewID:    "3a7471fc-1541-4ad0-a70e-07bcb9934e00",
			prepare:     func(target string) error { return safeUnzip(zipPath, target) },
			filePath:    filepath.Join("src", "main.go"),
			wantContent: "package sample\n",
		},
		{
			name:        "single file upload",
			reviewID:    "3a7471fc-1541-4ad0-a70e-07bcb9934e01",
			prepare:     func(target string) error { return saveReviewFile(target, singlePath, "upload.ts") },
			filePath:    "upload.ts",
			wantContent: "export const value = 1;\n",
		},
		{
			name:        "pasted code",
			reviewID:    "3a7471fc-1541-4ad0-a70e-07bcb9934e02",
			prepare:     func(target string) error { return saveReviewFile(target, pastedPath, "pasted.ts") },
			filePath:    "pasted.ts",
			wantContent: "export const pasted = true;\n",
		},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			target, err := service.prepareReviewWorkspace(projectID, test.reviewID, test.prepare)
			if err != nil {
				t.Fatalf("prepareReviewWorkspace returned an error: %v", err)
			}
			expectedPath, err := service.ReviewFilesPath(projectID, test.reviewID)
			if err != nil {
				t.Fatal(err)
			}
			if target != expectedPath {
				t.Fatalf("workspace path = %q, want %q", target, expectedPath)
			}
			content, err := os.ReadFile(filepath.Join(target, test.filePath))
			if err != nil {
				t.Fatalf("saved review file is missing: %v", err)
			}
			if string(content) != test.wantContent {
				t.Fatalf("saved review contents = %q, want %q", content, test.wantContent)
			}
		})
	}
}

func TestDeleteReviewWorkspaceRemovesOnlySelectedReview(t *testing.T) {
	service := &Service{WorkDir: t.TempDir()}
	projectID := "0e1170fc-d7bc-4fa8-83aa-68154bde6351"
	reviewID := "3a7471fc-1541-4ad0-a70e-07bcb9934e00"
	otherReviewID := "3a7471fc-1541-4ad0-a70e-07bcb9934e01"

	selectedPath, err := service.ReviewFilesPath(projectID, reviewID)
	if err != nil {
		t.Fatal(err)
	}
	otherPath, err := service.ReviewFilesPath(projectID, otherReviewID)
	if err != nil {
		t.Fatal(err)
	}
	repositoryPath, err := service.RepositoryPath(projectID)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{
		filepath.Join(selectedPath, "source.ts"),
		filepath.Join(otherPath, "source.ts"),
		filepath.Join(repositoryPath, "README.md"),
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("saved"), 0600); err != nil {
			t.Fatal(err)
		}
	}

	if err := service.DeleteReviewWorkspace(projectID, reviewID); err != nil {
		t.Fatalf("DeleteReviewWorkspace returned an error: %v", err)
	}
	if _, err := os.Stat(filepath.Dir(selectedPath)); !os.IsNotExist(err) {
		t.Fatalf("selected review workspace still exists or stat failed: %v", err)
	}
	for _, path := range []string{filepath.Join(otherPath, "source.ts"), filepath.Join(repositoryPath, "README.md")} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("unrelated workspace file %q was removed: %v", path, err)
		}
	}
}

func TestDeleteProjectWorkspaceRemovesOnlySelectedProject(t *testing.T) {
	service := &Service{WorkDir: t.TempDir()}
	projectID := "0e1170fc-d7bc-4fa8-83aa-68154bde6351"
	otherProjectID := "0e1170fc-d7bc-4fa8-83aa-68154bde6352"
	projectPath, err := service.ProjectWorkspacePath(projectID)
	if err != nil {
		t.Fatal(err)
	}
	otherProjectPath, err := service.ProjectWorkspacePath(otherProjectID)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{filepath.Join(projectPath, "reviews", "data"), filepath.Join(otherProjectPath, "reviews", "data")} {
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("saved"), 0600); err != nil {
			t.Fatal(err)
		}
	}

	if err := service.DeleteProjectWorkspace(projectID); err != nil {
		t.Fatalf("DeleteProjectWorkspace returned an error: %v", err)
	}
	if _, err := os.Stat(projectPath); !os.IsNotExist(err) {
		t.Fatalf("selected project workspace still exists or stat failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(otherProjectPath, "reviews", "data")); err != nil {
		t.Fatalf("other project workspace was removed: %v", err)
	}
	if err := service.DeleteProjectWorkspace("../other"); err == nil {
		t.Fatal("DeleteProjectWorkspace accepted an invalid project ID")
	}
}

func TestPrepareReviewWorkspaceRemovesPartialSourceOnFailure(t *testing.T) {
	service := &Service{WorkDir: t.TempDir()}
	projectID := "0e1170fc-d7bc-4fa8-83aa-68154bde6351"
	reviewID := "3a7471fc-1541-4ad0-a70e-07bcb9934e03"
	target, err := service.ReviewFilesPath(projectID, reviewID)
	if err != nil {
		t.Fatal(err)
	}

	_, err = service.prepareReviewWorkspace(projectID, reviewID, func(destination string) error {
		if err := os.WriteFile(filepath.Join(destination, "partial.txt"), []byte("incomplete"), 0600); err != nil {
			return err
		}
		return errors.New("invalid source")
	})
	if err == nil {
		t.Fatal("expected source preparation to fail")
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("incomplete workspace still exists, stat error = %v", err)
	}
}

func TestEnsureRepositoryClonesGitfolioIntoProjectWorkspace(t *testing.T) {
	if os.Getenv("RUN_GITHUB_INTEGRATION_TESTS") != "1" {
		t.Skip("set RUN_GITHUB_INTEGRATION_TESTS=1 to fetch the public GitHub test repository")
	}

	service := &Service{WorkDir: t.TempDir()}
	projectID := "0e1170fc-d7bc-4fa8-83aa-68154bde6351"
	target, err := service.RepositoryPath(projectID)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	if err := service.ensureRepository(ctx, target, "https://github.com/github-samples/gitfolio.git", "main"); err != nil {
		t.Fatalf("ensureRepository failed for the requested sample: %v", err)
	}
	if !hasGitRepository(target) {
		t.Fatalf("Git checkout was not retained at %q", target)
	}
	if entries, err := os.ReadDir(target); err != nil || len(entries) < 2 {
		t.Fatalf("expected cloned source files in %q, entries=%d, error=%v", target, len(entries), err)
	}
}

func TestSafeUnzipRejectsTraversal(t *testing.T) {
	root := t.TempDir()
	zipPath := filepath.Join(root, "unsafe.zip")
	createReviewZip(t, zipPath, "../escaped.txt", "should not escape")
	destination := filepath.Join(root, "source")
	if err := os.MkdirAll(destination, 0700); err != nil {
		t.Fatal(err)
	}

	if err := safeUnzip(zipPath, destination); err == nil {
		t.Fatal("expected ZIP traversal entry to be rejected")
	}
	if _, err := os.Stat(filepath.Join(root, "escaped.txt")); !os.IsNotExist(err) {
		t.Fatalf("ZIP entry escaped the workspace, stat error = %v", err)
	}
}

func TestPushRepositoryCreatesAndPushesBranch(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git executable is not installed")
	}

	root := t.TempDir()
	remote := filepath.Join(root, "remote.git")
	seed := filepath.Join(root, "seed")
	projectID := "0e1170fc-d7bc-4fa8-83aa-68154bde6351"
	checkout := filepath.Join(root, "projects", projectID, "repository")

	runGitTest(t, root, "init", "--bare", remote)
	if err := os.MkdirAll(seed, 0700); err != nil {
		t.Fatal(err)
	}
	runGitTest(t, seed, "init")
	runGitTest(t, seed, "config", "user.name", "Test User")
	runGitTest(t, seed, "config", "user.email", "test@example.com")
	if err := os.WriteFile(filepath.Join(seed, "README.md"), []byte("initial\n"), 0600); err != nil {
		t.Fatal(err)
	}
	runGitTest(t, seed, "add", "README.md")
	runGitTest(t, seed, "commit", "-m", "initial")
	runGitTest(t, seed, "branch", "-M", "main")
	runGitTest(t, seed, "remote", "add", "origin", remote)
	if output, err := runGitTestCommand(seed, "push", "-u", "origin", "main"); err != nil {
		if runtime.GOOS == "windows" && strings.Contains(strings.ToLower(err.Error()), "0xc0000005") {
			t.Skipf("local Git push crashes in this Windows environment: %s", strings.TrimSpace(string(output)))
		}
		t.Fatalf("initial Git push failed: %v: %s", err, strings.TrimSpace(string(output)))
	}
	runGitTest(t, root, "--git-dir", remote, "symbolic-ref", "HEAD", "refs/heads/main")

	if err := os.MkdirAll(filepath.Dir(checkout), 0700); err != nil {
		t.Fatal(err)
	}
	runGitTest(t, root, "clone", remote, checkout)

	if err := os.WriteFile(filepath.Join(checkout, "change.txt"), []byte("pushed\n"), 0600); err != nil {
		t.Fatal(err)
	}
	service := &Service{WorkDir: root}
	branch, commit, err := service.PushRepository(projectID, "feature/review-fixes", true, "Test User", "test@example.com")
	if err != nil {
		t.Fatalf("PushRepository returned an error: %v", err)
	}
	if branch != "feature/review-fixes" || commit == "" {
		t.Fatalf("PushRepository returned branch %q and commit %q", branch, commit)
	}

	showRef := exec.Command("git", "--git-dir", remote, "show-ref", "--verify", "refs/heads/feature/review-fixes")
	if output, err := showRef.CombinedOutput(); err != nil {
		t.Fatalf("new branch was not pushed: %v: %s", err, strings.TrimSpace(string(output)))
	}
}

func createReviewZip(t *testing.T, zipPath, entryName, content string) {
	t.Helper()
	file, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(file)
	entry, err := writer.Create(entryName)
	if err != nil {
		file.Close()
		t.Fatal(err)
	}
	if _, err := io.WriteString(entry, content); err != nil {
		writer.Close()
		file.Close()
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
}

func runGitTest(t *testing.T, workingDirectory string, args ...string) {
	t.Helper()
	output, err := runGitTestCommand(workingDirectory, args...)
	if err != nil {
		t.Fatalf("git %s failed: %v: %s", strings.Join(args, " "), err, strings.TrimSpace(string(output)))
	}
}

func runGitTestCommand(workingDirectory string, args ...string) ([]byte, error) {
	command := exec.Command("git", args...)
	command.Dir = workingDirectory
	command.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	output, err := command.CombinedOutput()
	return output, err
}
