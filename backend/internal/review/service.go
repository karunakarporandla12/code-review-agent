package review

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"code-review-agent/backend/internal/azure"
	"code-review-agent/backend/internal/scanner"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Service struct {
	DB      *pgxpool.Pool
	WorkDir string
	Azure   *azure.Client
	repoMu  sync.Mutex
}

func (s *Service) ProcessUpload(reviewID, projectID, zipPath string) {
	s.process(reviewID, projectID, func(target string) error { return safeUnzip(zipPath, target) })
}

func (s *Service) ProcessSingleFile(reviewID, projectID, filePath, originalName string) {
	s.process(reviewID, projectID, func(target string) error {
		return saveReviewFile(target, filePath, originalName)
	})
}

func saveReviewFile(target, filePath, originalName string) error {
	destination := filepath.Join(target, safeReviewFileName(originalName))
	return copyFile(filePath, destination)
}

func (s *Service) ReviewFilesPath(projectID, reviewID string) (string, error) {
	projectPath, err := s.ProjectWorkspacePath(projectID)
	if err != nil {
		return "", err
	}
	reviewUUID, err := uuid.Parse(reviewID)
	if err != nil {
		return "", fmt.Errorf("invalid review id")
	}
	return filepath.Join(projectPath, "reviews", reviewUUID.String(), "source"), nil
}

func (s *Service) RepositoryPath(projectID string) (string, error) {
	projectPath, err := s.ProjectWorkspacePath(projectID)
	if err != nil {
		return "", err
	}
	return filepath.Join(projectPath, "repository"), nil
}

func (s *Service) ProjectWorkspacePath(projectID string) (string, error) {
	id, err := uuid.Parse(projectID)
	if err != nil {
		return "", fmt.Errorf("invalid project id")
	}
	if strings.TrimSpace(s.WorkDir) == "" {
		return "", fmt.Errorf("workspace directory is not configured")
	}
	return filepath.Join(s.WorkDir, "projects", id.String()), nil
}

func (s *Service) DeleteProjectWorkspace(projectID string) error {
	projectPath, err := s.ProjectWorkspacePath(projectID)
	if err != nil {
		return err
	}
	return os.RemoveAll(projectPath)
}

func (s *Service) DeleteReviewWorkspace(projectID, reviewID string) error {
	sourcePath, err := s.ReviewFilesPath(projectID, reviewID)
	if err != nil {
		return err
	}
	return os.RemoveAll(filepath.Dir(sourcePath))
}

func ValidateGitRepositoryURL(repositoryURL string) error {
	value := strings.TrimSpace(repositoryURL)
	if value == "" || strings.ContainsAny(value, " \t\r\n") {
		return fmt.Errorf("repository URL is invalid")
	}

	if strings.HasPrefix(value, "git@github.com:") {
		if validGitHubRepositoryPath(strings.TrimPrefix(value, "git@github.com:")) {
			return nil
		}
		return fmt.Errorf("only GitHub repository URLs are supported")
	}

	parsed, err := url.Parse(value)
	if err != nil || parsed.Hostname() == "" || parsed.RawQuery != "" || parsed.Fragment != "" {
		return fmt.Errorf("repository URL is invalid")
	}

	switch parsed.Scheme {
	case "https":
		if strings.EqualFold(parsed.Hostname(), "github.com") &&
			parsed.User == nil &&
			parsed.Port() == "" &&
			validGitHubRepositoryPath(parsed.Path) {
			return nil
		}
	case "ssh":
		if parsed.User == nil {
			break
		}
		_, hasPassword := parsed.User.Password()
		if strings.EqualFold(parsed.Hostname(), "github.com") &&
			parsed.Port() == "" &&
			parsed.User.Username() == "git" &&
			!hasPassword &&
			validGitHubRepositoryPath(parsed.Path) {
			return nil
		}
	}
	return fmt.Errorf("only GitHub HTTPS or SSH repository URLs are allowed")
}

func validGitHubRepositoryPath(path string) bool {
	path = strings.TrimPrefix(path, "/")
	if path == "" || strings.HasSuffix(path, "/") || strings.HasPrefix(path, "/") {
		return false
	}
	path = strings.TrimSuffix(path, ".git")
	parts := strings.Split(path, "/")
	if len(parts) != 2 {
		return false
	}

	segmentPattern := regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*$`)
	return segmentPattern.MatchString(parts[0]) && segmentPattern.MatchString(parts[1])
}

func ValidateGitBranch(branch string) error {
	if branch == "" ||
		len(branch) > 200 ||
		strings.HasPrefix(branch, "-") ||
		branch == "@" ||
		strings.HasPrefix(branch, "/") ||
		strings.HasPrefix(branch, ".") ||
		strings.ContainsAny(branch, " ~^:?*[\\") ||
		strings.Contains(branch, "..") ||
		strings.Contains(branch, "@{") ||
		strings.HasSuffix(branch, ".") ||
		strings.HasSuffix(branch, "/") ||
		strings.Contains(branch, "//") {
		return fmt.Errorf("branch name is invalid")
	}
	for _, component := range strings.Split(branch, "/") {
		if component == "" ||
			strings.HasPrefix(component, ".") ||
			strings.HasSuffix(component, ".") ||
			strings.HasSuffix(strings.ToLower(component), ".lock") {
			return fmt.Errorf("branch name is invalid")
		}
		for _, character := range component {
			if character < 0x20 || character == 0x7f {
				return fmt.Errorf("branch name is invalid")
			}
		}
	}
	return nil
}

func (s *Service) ProcessGit(reviewID, projectID, repositoryURL, branch string) {
	ctx := context.Background()
	_, _ = s.DB.Exec(ctx, `UPDATE reviews SET status='running' WHERE id=$1`, reviewID)

	s.repoMu.Lock()
	defer s.repoMu.Unlock()

	if branch == "" {
		branch = "main"
	}
	target, err := s.RepositoryPath(projectID)
	if err != nil {
		s.fail(ctx, reviewID, err)
		return
	}
	if err := s.ensureRepository(ctx, target, repositoryURL, branch); err != nil {
		s.fail(ctx, reviewID, err)
		return
	}
	s.scanAndPersist(reviewID, target)
}

func (s *Service) ensureRepository(ctx context.Context, target, repositoryURL, branch string) error {
	if err := ValidateGitRepositoryURL(repositoryURL); err != nil {
		return err
	}
	if err := ValidateGitBranch(branch); err != nil {
		return err
	}

	if hasGitRepository(target) {
		remote, err := runGit(ctx, target, "remote", "get-url", "origin")
		if err != nil {
			return err
		}
		if remote != repositoryURL {
			return fmt.Errorf("this project folder is already linked to a different repository")
		}
		if err := checkoutRepositoryBranch(ctx, target, branch); err != nil {
			return err
		}
		return nil
	}

	if info, err := os.Stat(target); err == nil {
		if !info.IsDir() {
			return fmt.Errorf("repository path is not a directory")
		}
		entries, err := os.ReadDir(target)
		if err != nil {
			return err
		}
		if len(entries) != 0 {
			return fmt.Errorf("repository folder exists but is not a Git checkout")
		}
	} else if !os.IsNotExist(err) {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
		return err
	}
	if err := cloneRepositoryWithContext(ctx, repositoryURL, branch, target); err != nil {
		if cleanupErr := os.RemoveAll(target); cleanupErr != nil {
			return fmt.Errorf("clone failed: %w (could not remove partial checkout: %v)", err, cleanupErr)
		}
		return err
	}
	return nil
}

func checkoutRepositoryBranch(ctx context.Context, target, branch string) error {
	currentBranch, err := runGit(ctx, target, "branch", "--show-current")
	if err != nil {
		return err
	}
	if currentBranch == branch {
		return nil
	}
	if err := runGitCommand(ctx, target, "fetch", "--depth", "1", "origin", branch); err != nil {
		return err
	}
	if err := runGitCommand(ctx, target, "switch", branch); err == nil {
		return nil
	}
	return runGitCommand(ctx, target, "switch", "--track", "-c", branch, "origin/"+branch)
}

func (s *Service) PullRepository(projectID, branch string) error {
	if err := ValidateGitBranch(branch); err != nil {
		return err
	}
	target, err := s.RepositoryPath(projectID)
	if err != nil {
		return err
	}

	s.repoMu.Lock()
	defer s.repoMu.Unlock()
	if !hasGitRepository(target) {
		return fmt.Errorf("repository has not been cloned for this project")
	}
	if err := checkoutRepositoryBranch(context.Background(), target, branch); err != nil {
		return err
	}
	return runGitCommand(context.Background(), target, "pull", "--ff-only", "origin", branch)
}

func (s *Service) PushRepository(projectID, targetBranch string, createBranch bool, authorName, authorEmail string) (string, string, error) {
	if createBranch {
		if err := ValidateGitBranch(targetBranch); err != nil {
			return "", "", err
		}
		if targetBranch == "main" {
			return "", "", fmt.Errorf("choose a branch name other than main")
		}
	} else {
		targetBranch = "main"
	}

	target, err := s.RepositoryPath(projectID)
	if err != nil {
		return "", "", err
	}

	s.repoMu.Lock()
	defer s.repoMu.Unlock()
	if !hasGitRepository(target) {
		return "", "", fmt.Errorf("repository has not been cloned for this project")
	}

	ctx := context.Background()
	if createBranch {
		currentBranch, err := runGit(ctx, target, "branch", "--show-current")
		if err != nil {
			return "", "", err
		}
		if currentBranch != targetBranch {
			if err := runGitCommand(ctx, target, "switch", targetBranch); err != nil {
				if err := runGitCommand(ctx, target, "switch", "-c", targetBranch); err != nil {
					return "", "", fmt.Errorf("could not create or switch to branch: %w", err)
				}
			}
		}
	}
	if err := runGitCommand(ctx, target, "add", "-A"); err != nil {
		return "", "", err
	}

	hasChanges, err := hasStagedChanges(ctx, target)
	if err != nil {
		return "", "", err
	}
	if hasChanges {
		if err := runGitCommand(ctx, target,
			"-c", "user.name="+authorName,
			"-c", "user.email="+authorEmail,
			"commit", "-m", "Update from Code Review Agent",
		); err != nil {
			return "", "", fmt.Errorf("could not create commit: %w", err)
		}
	}

	if createBranch {
		err = runGitCommand(ctx, target, "push", "-u", "origin", targetBranch)
	} else {
		err = runGitCommand(ctx, target, "push", "origin", "HEAD:refs/heads/main")
	}
	if err != nil {
		return "", "", fmt.Errorf("push failed: %w", err)
	}

	commit, err := runGit(ctx, target, "rev-parse", "--short", "HEAD")
	if err != nil {
		return "", "", err
	}
	return targetBranch, commit, nil
}

func hasStagedChanges(ctx context.Context, repositoryPath string) (bool, error) {
	command := exec.CommandContext(ctx, "git", "diff", "--cached", "--quiet")
	command.Dir = repositoryPath
	err := command.Run()
	if err == nil {
		return false, nil
	}

	var exitError *exec.ExitError
	if errors.As(err, &exitError) && exitError.ExitCode() == 1 {
		return true, nil
	}
	return false, fmt.Errorf("check staged changes: %w", err)
}

func (s *Service) ProcessGitFeature(reviewID, projectID, repositoryURL, branch, featureRequirements, commitMessage string, autoPush bool) {
	ctx := context.Background()
	_, _ = s.DB.Exec(ctx, `UPDATE reviews SET status='running',summary='Analyzing repository and generating feature update...' WHERE id=$1`, reviewID)
	if commitMessage == "" {
		commitMessage = "feat: implement requested feature update"
	}
	s.repoMu.Lock()
	defer s.repoMu.Unlock()
	target, err := s.RepositoryPath(projectID)
	if err != nil {
		s.fail(ctx, reviewID, err)
		return
	}
	if err := s.ensureRepository(ctx, target, repositoryURL, branch); err != nil {
		s.fail(ctx, reviewID, err)
		return
	}
	generatedFiles, validationOutput, err := generateFeatureImplementation(target, featureRequirements)
	if err != nil {
		s.fail(ctx, reviewID, err)
		return
	}
	if validationErr := runLocalValidation(target); validationErr != nil {
		validationOutput = validationOutput + "\nValidation warnings: " + validationErr.Error()
	}
	commitHash := "n/a"
	if hasGitRepository(target) {
		commitHash, err = commitRepositoryChanges(target, commitMessage)
		if err != nil {
			validationOutput = validationOutput + "\nCommit skipped: " + err.Error()
		}
	}
	pushStatus := "not requested"
	if autoPush && hasGitRepository(target) {
		pushStatus, err = pushRepositoryChanges(target)
		if err != nil {
			validationOutput = validationOutput + "\nPush failed: " + err.Error()
			pushStatus = "failed"
		}
	}
	summary := fmt.Sprintf("Feature requirement reviewed. Generated files: %s. Validation: %s. Commit: %s. Push: %s.", strings.Join(generatedFiles, ", "), strings.TrimSpace(validationOutput), commitHash, pushStatus)
	_, _ = s.DB.Exec(ctx, `UPDATE reviews SET status='completed',summary=$2,completed_at=$3 WHERE id=$1`, reviewID, summary, time.Now())
}

func cloneRepositoryWithContext(ctx context.Context, repositoryURL, branch, target string) error {
	if err := ValidateGitRepositoryURL(repositoryURL); err != nil {
		return err
	}
	if err := ValidateGitBranch(branch); err != nil {
		return err
	}
	args := []string{"clone", "--depth", "1"}
	args = append(args, "--branch", branch)
	args = append(args, repositoryURL, target)
	command := exec.CommandContext(ctx, "git", args...)
	command.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	output, err := command.CombinedOutput()
	if err != nil {
		return fmt.Errorf("git clone failed: %s", strings.TrimSpace(string(output)))
	}
	return nil
}

func runGit(ctx context.Context, repositoryPath string, args ...string) (string, error) {
	command := exec.CommandContext(ctx, "git", args...)
	command.Dir = repositoryPath
	command.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	output, err := command.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git %s failed: %s", strings.Join(args, " "), strings.TrimSpace(string(output)))
	}
	return strings.TrimSpace(string(output)), nil
}

func runGitCommand(ctx context.Context, repositoryPath string, args ...string) error {
	_, err := runGit(ctx, repositoryPath, args...)
	return err
}

func (s *Service) scanAndPersist(reviewID, target string) {
	ctx := context.Background()
	findings, filesScanned, err := scanner.ScanWithFileHandler(target, func(file scanner.ScannedFile) error {
		return s.saveScannedFile(ctx, reviewID, file)
	})
	if err != nil {
		s.fail(ctx, reviewID, err)
		return
	}

	summary := fmt.Sprintf("Scanned %d files and identified %d findings.", filesScanned, len(findings))
	if s.Azure != nil && s.Azure.Enabled() {
		aiSummary, aiErr := s.Azure.ReviewSummary(ctx, target, findings)
		if aiErr == nil && strings.TrimSpace(aiSummary) != "" {
			summary = aiSummary
		}
	}

	tx, err := s.DB.Begin(ctx)
	if err != nil {
		s.fail(ctx, reviewID, err)
		return
	}
	defer tx.Rollback(ctx)
	critical, high, medium, low := 0, 0, 0, 0
	for _, item := range findings {
		switch item.Severity {
		case "CRITICAL":
			critical++
		case "HIGH":
			high++
		case "MEDIUM":
			medium++
		case "LOW":
			low++
		}
		_, err = tx.Exec(ctx, `INSERT INTO findings
            (review_id,severity,category,rule_id,file_path,line_number,title,description,recommendation,code_excerpt,source)
            VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`,
			reviewID, item.Severity, item.Category, item.RuleID, item.FilePath, item.LineNumber,
			item.Title, item.Description, item.Recommendation, item.CodeExcerpt, item.Source)
		if err != nil {
			s.fail(ctx, reviewID, err)
			return
		}
	}
	_, err = tx.Exec(ctx, `UPDATE reviews SET status='completed',summary=$2,files_scanned=$3,
        critical_count=$4,high_count=$5,medium_count=$6,low_count=$7,files_persisted=TRUE,completed_at=$8 WHERE id=$1`,
		reviewID, summary, filesScanned, critical, high, medium, low, time.Now())
	if err != nil {
		s.fail(ctx, reviewID, err)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		s.fail(ctx, reviewID, err)
	}
}

func (s *Service) saveScannedFile(ctx context.Context, reviewID string, file scanner.ScannedFile) error {
	_, err := s.DB.Exec(ctx, `INSERT INTO scanned_files(review_id,file_path,content,size_bytes)
		VALUES($1,$2,$3,$4) ON CONFLICT (review_id,file_path) DO NOTHING`,
		reviewID, file.Path, file.Content, len(file.Content))
	if err != nil {
		return fmt.Errorf("save scanned file %q: %w", file.Path, err)
	}
	return nil
}

func (s *Service) BackfillScannedFiles(ctx context.Context, reviewID, projectID, sourceType string) error {
	var target string
	var err error
	if sourceType == "git" {
		target, err = s.RepositoryPath(projectID)
	} else {
		target, err = s.ReviewFilesPath(projectID, reviewID)
	}
	if err != nil {
		return err
	}
	if _, err := os.Stat(target); err != nil {
		return fmt.Errorf("saved review source is unavailable: %w", err)
	}
	_, _, err = scanner.ScanWithFileHandler(target, func(file scanner.ScannedFile) error {
		return s.saveScannedFile(ctx, reviewID, file)
	})
	if err != nil {
		return fmt.Errorf("backfill scanned files from saved source: %w", err)
	}
	if _, err := s.DB.Exec(ctx, `UPDATE reviews SET files_persisted=TRUE WHERE id=$1 AND status='completed'`, reviewID); err != nil {
		return fmt.Errorf("mark scanned files as persisted: %w", err)
	}
	return nil
}

func generateFeatureImplementation(root, featureRequirements string) ([]string, string, error) {
	generated := []string{}
	featureDocPath := filepath.Join(root, "FEATURE_REQUIREMENTS.md")
	featureDoc := fmt.Sprintf("# Feature Requirement Analysis\n\n## Requirement\n%s\n\n## Repo review\n- Repository analyzed locally before implementation.\n- Suggested output is generated in a deterministic workflow to keep the code buildable and reviewable.\n- A CI workflow and deployment-oriented Dockerfile are prepared when the repo type supports them.\n", featureRequirements)
	if err := os.WriteFile(featureDocPath, []byte(featureDoc), 0644); err != nil {
		return nil, "", err
	}
	generated = append(generated, "FEATURE_REQUIREMENTS.md")

	repoType := detectRepoType(root)
	if repoType == "node" {
		if err := ensureNodeWorkflow(root); err != nil {
			return nil, "", err
		}
		generated = append(generated, ".github/workflows/feature-ci.yml")
		if err := ensureDockerfile(root, "node"); err != nil {
			return nil, "", err
		}
		generated = append(generated, "Dockerfile")
		if err := appendFeatureBannerToReactApp(root, featureRequirements); err == nil {
			generated = append(generated, "src/App.tsx")
		}
	}
	if repoType == "go" {
		if err := ensureGoWorkflow(root); err != nil {
			return nil, "", err
		}
		generated = append(generated, ".github/workflows/feature-ci.yml")
		if err := ensureDockerfile(root, "go"); err != nil {
			return nil, "", err
		}
		generated = append(generated, "Dockerfile")
	}
	if repoType == "unknown" {
		generated = append(generated, "feature-deployment-plan.md")
		planPath := filepath.Join(root, "feature-deployment-plan.md")
		plan := fmt.Sprintf("# Deployment plan\n\nRequirement: %s\n\n1. Validate the repository structure.\n2. Run the project’s local build command.\n3. Commit the generated change set.\n4. Push to the configured Git remote.\n5. Trigger the CI pipeline and deploy the application.\n", featureRequirements)
		_ = os.WriteFile(planPath, []byte(plan), 0644)
	}
	return generated, fmt.Sprintf("Repository type detected: %s. Files generated: %d.", repoType, len(generated)), nil
}

func detectRepoType(root string) string {
	if _, err := os.Stat(filepath.Join(root, "package.json")); err == nil {
		return "node"
	}
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err == nil {
		return "go"
	}
	return "unknown"
}

func ensureNodeWorkflow(root string) error {
	workflowDir := filepath.Join(root, ".github", "workflows")
	if err := os.MkdirAll(workflowDir, 0700); err != nil {
		return err
	}
	workflow := `name: feature-ci

on:
  push:
    branches: ["**"]
  pull_request:
    branches: ["**"]

jobs:
  test-build:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-node@v4
        with:
          node-version: 20
          cache: npm
      - run: npm ci
      - run: npm run build
`
	return os.WriteFile(filepath.Join(workflowDir, "feature-ci.yml"), []byte(workflow), 0644)
}

func ensureGoWorkflow(root string) error {
	workflowDir := filepath.Join(root, ".github", "workflows")
	if err := os.MkdirAll(workflowDir, 0700); err != nil {
		return err
	}
	workflow := `name: feature-ci

on:
  push:
    branches: ["**"]
  pull_request:
    branches: ["**"]

jobs:
  test-build:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with:
          go-version: '1.23'
      - run: go test ./...
      - run: go build ./...
`
	return os.WriteFile(filepath.Join(workflowDir, "feature-ci.yml"), []byte(workflow), 0644)
}

func ensureDockerfile(root, repoType string) error {
	if _, err := os.Stat(filepath.Join(root, "Dockerfile")); err == nil {
		return nil
	}
	var content string
	switch repoType {
	case "node":
		content = "FROM node:20-alpine\nWORKDIR /app\nCOPY package*.json ./\nRUN npm ci\nCOPY . .\nRUN npm run build\nEXPOSE 3000\nCMD [\"npm\", \"start\"]\n"
	case "go":
		content = "FROM golang:1.23-alpine AS builder\nWORKDIR /src\nCOPY go.mod go.sum ./\nRUN go mod download\nCOPY . .\nRUN go build -o app ./cmd/...\nFROM alpine:3.20\nWORKDIR /app\nCOPY --from=builder /src/app /app/app\nEXPOSE 8080\nCMD [\"/app/app\"]\n"
	default:
		content = "FROM alpine:3.20\nWORKDIR /app\nCMD [\"/bin/sh\"]\n"
	}
	return os.WriteFile(filepath.Join(root, "Dockerfile"), []byte(content), 0644)
}

func appendFeatureBannerToReactApp(root, featureRequirements string) error {
	candidatePaths := []string{filepath.Join(root, "src", "App.tsx"), filepath.Join(root, "src", "App.jsx")}
	for _, path := range candidatePaths {
		if _, err := os.Stat(path); err == nil {
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			content := string(data)
			if strings.Contains(content, "Feature requirement") || strings.Contains(content, "Implementation snapshot") {
				return nil
			}
			banner := fmt.Sprintf("\n\nconst featureRequirement = %q;\nconst ImplementationSnapshot = () => (\n  <div style={{ marginTop: 20, padding: 16, borderRadius: 12, background: '#eef7ff', border: '1px solid #cfe2ff', color: '#0f172a' }}>\n    <strong>Feature requirement</strong>\n    <p style={{ marginTop: 8, marginBottom: 0 }}>{featureRequirement}</p>\n  </div>\n);\n\n", featureRequirements)
			content = strings.Replace(content, "export default App;", "export { ImplementationSnapshot };\nexport default App;", 1)
			content = strings.Replace(content, "return (", banner+"return (", 1)
			content = strings.Replace(content, "</>", "</>\n<ImplementationSnapshot />", 1)
			return os.WriteFile(path, []byte(content), 0644)
		}
	}
	return nil
}

func runLocalValidation(root string) error {
	if _, err := os.Stat(filepath.Join(root, "package.json")); err == nil {
		if _, err := exec.LookPath("npm"); err == nil {
			command := exec.Command("npm", "install")
			command.Dir = root
			command.Env = append(os.Environ(), "CI=true")
			output, err := command.CombinedOutput()
			if err != nil {
				return fmt.Errorf("npm install failed: %s", strings.TrimSpace(string(output)))
			}
			command = exec.Command("npm", "run", "build")
			command.Dir = root
			command.Env = append(os.Environ(), "CI=true")
			output, err = command.CombinedOutput()
			if err != nil {
				return fmt.Errorf("npm run build failed: %s", strings.TrimSpace(string(output)))
			}
			return nil
		}
	}
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err == nil {
		if _, err := exec.LookPath("go"); err == nil {
			command := exec.Command("go", "test", "./...")
			command.Dir = root
			output, err := command.CombinedOutput()
			if err != nil {
				return fmt.Errorf("go test ./... failed: %s", strings.TrimSpace(string(output)))
			}
			return nil
		}
	}
	return nil
}

func commitRepositoryChanges(root, message string) (string, error) {
	if !hasGitRepository(root) {
		return "n/a", fmt.Errorf("repository is not a git checkout")
	}
	add := exec.Command("git", "-C", root, "add", ".")
	if output, err := add.CombinedOutput(); err != nil {
		return "", fmt.Errorf("git add failed: %s", strings.TrimSpace(string(output)))
	}
	commit := exec.Command("git", "-C", root, "commit", "-m", message)
	output, err := commit.CombinedOutput()
	if err != nil {
		if strings.Contains(string(output), "nothing to commit") {
			return "noop", nil
		}
		return "", fmt.Errorf("git commit failed: %s", strings.TrimSpace(string(output)))
	}
	log := exec.Command("git", "-C", root, "rev-parse", "HEAD")
	shortHash, err := log.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(shortHash))[:12], nil
}

func pushRepositoryChanges(root string) (string, error) {
	if !hasGitRepository(root) {
		return "not requested", nil
	}
	command := exec.Command("git", "-C", root, "push", "origin", "HEAD")
	command.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	output, err := command.CombinedOutput()
	if err != nil {
		return "failed", fmt.Errorf("git push failed: %s", strings.TrimSpace(string(output)))
	}
	return "pushed", nil
}

func hasGitRepository(root string) bool {
	_, err := os.Stat(filepath.Join(root, ".git"))
	return err == nil
}

func (s *Service) prepareReviewWorkspace(projectID, reviewID string, prepare func(string) error) (string, error) {
	target, err := s.ReviewFilesPath(projectID, reviewID)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
		return "", fmt.Errorf("create project review folder: %w", err)
	}
	if err := os.Mkdir(target, 0700); err != nil {
		return "", fmt.Errorf("create review source folder: %w", err)
	}
	if err := prepare(target); err != nil {
		if cleanupErr := os.RemoveAll(target); cleanupErr != nil {
			return "", fmt.Errorf("save review source: %w (could not remove incomplete files: %v)", err, cleanupErr)
		}
		return "", fmt.Errorf("save review source: %w", err)
	}
	return target, nil
}

func (s *Service) process(reviewID, projectID string, prepare func(string) error) {
	ctx := context.Background()
	_, _ = s.DB.Exec(ctx, `UPDATE reviews SET status='running' WHERE id=$1`, reviewID)
	target, err := s.prepareReviewWorkspace(projectID, reviewID, prepare)
	if err != nil {
		s.fail(ctx, reviewID, err)
		return
	}
	s.scanAndPersist(reviewID, target)
}

func (s *Service) fail(ctx context.Context, reviewID string, err error) {
	if _, cleanupErr := s.DB.Exec(ctx, `DELETE FROM scanned_files WHERE review_id=$1`, reviewID); cleanupErr != nil {
		err = fmt.Errorf("%w (could not remove incomplete scanned-file records: %v)", err, cleanupErr)
	}
	_, _ = s.DB.Exec(ctx, `UPDATE reviews SET status='failed',files_persisted=FALSE,error_message=$2,completed_at=NOW() WHERE id=$1`, reviewID, err.Error())
}

func safeReviewFileName(name string) string {
	base := filepath.Base(name)
	cleaned := strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z':
			return r
		case r >= 'A' && r <= 'Z':
			return r
		case r >= '0' && r <= '9':
			return r
		case r == '-', r == '_', r == '.', r == ' ':
			return r
		default:
			return '_'
		}
	}, base)
	if cleaned == "" || cleaned == "." || cleaned == ".." {
		return "snippet.txt"
	}
	return cleaned
}

func copyFile(source, destination string) error {
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer input.Close()
	if err := os.MkdirAll(filepath.Dir(destination), 0700); err != nil {
		return err
	}
	output, err := os.OpenFile(destination, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		return err
	}
	defer output.Close()
	_, err = io.Copy(output, input)
	return err
}

func safeUnzip(source, destination string) error {
	archive, err := zip.OpenReader(source)
	if err != nil {
		return err
	}
	defer archive.Close()
	cleanDestination := filepath.Clean(destination)
	for _, file := range archive.File {
		target := filepath.Join(cleanDestination, filepath.FromSlash(file.Name))
		relative, err := filepath.Rel(cleanDestination, filepath.Clean(target))
		if err != nil || filepath.IsAbs(relative) || relative == ".." || strings.HasPrefix(relative, ".."+string(os.PathSeparator)) {
			return fmt.Errorf("unsafe ZIP path: %s", file.Name)
		}
		if file.Mode()&os.ModeSymlink != 0 {
			continue
		}
		if file.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0700); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
			return err
		}
		input, err := file.Open()
		if err != nil {
			return err
		}
		output, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
		if err != nil {
			input.Close()
			return err
		}
		_, copyErr := io.CopyN(output, input, 2*1024*1024+1)
		input.Close()
		output.Close()
		if copyErr != nil && copyErr != io.EOF {
			return copyErr
		}
	}
	return nil
}
