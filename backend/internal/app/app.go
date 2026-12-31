package app

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"code-review-agent/backend/internal/auth"
	"code-review-agent/backend/internal/azure"
	"code-review-agent/backend/internal/config"
	"code-review-agent/backend/internal/database"
	"code-review-agent/backend/internal/models"
	"code-review-agent/backend/internal/respond"
	reviewservice "code-review-agent/backend/internal/review"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type App struct {
	cfg     config.Config
	db      *pgxpool.Pool
	reviews *reviewservice.Service
}

func New(cfg config.Config, db *pgxpool.Pool) *App {
	if err := database.EnsureSchema(context.Background(), db); err != nil {
		panic(err)
	}
	return &App{cfg: cfg, db: db, reviews: &reviewservice.Service{DB: db, WorkDir: cfg.WorkDir, Azure: azure.NewClient(cfg)}}
}

func (a *App) Routes() http.Handler {
	router := chi.NewRouter()
	router.Use(middleware.RequestID, middleware.RealIP, middleware.Recoverer)
	router.Use(a.cors)
	router.Get("/health", a.health)
	router.Post("/api/auth/register", a.register)
	router.Post("/api/auth/login", a.login)
	router.Post("/api/webhooks/github", a.githubWebhook)
	router.Group(func(protected chi.Router) {
		protected.Use(auth.Middleware(a.cfg.JWTSecret))
		protected.Get("/api/me", a.me)
		protected.Get("/api/projects", a.listProjects)
		protected.Get("/api/projects/{projectID}", a.getProject)
		protected.Post("/api/projects", a.createProject)
		protected.Delete("/api/projects/{projectID}", a.deleteProject)
		protected.Post("/api/projects/{projectID}/repository/pull", a.pullProjectRepository)
		protected.Post("/api/projects/{projectID}/repository/push", a.pushProjectRepository)
		protected.Post("/api/projects/generate", a.generateProject)
		protected.Get("/api/projects/generated", a.listGeneratedProjects)
		protected.Get("/api/projects/generated/{generatedProjectID}", a.getGeneratedProject)
		protected.Get("/api/projects/generated/{generatedProjectID}/file", a.getGeneratedProjectFile)
		protected.Put("/api/projects/generated/{generatedProjectID}/file", a.saveGeneratedProjectFile)
		protected.Post("/api/projects/generated/{generatedProjectID}/sync-git", a.syncGeneratedProjectGit)
		protected.Get("/api/projects/{projectID}/reviews", a.listReviews)
		protected.Delete("/api/projects/{projectID}/reviews/{reviewID}", a.deleteReview)
		protected.Post("/api/projects/{projectID}/reviews/upload", a.uploadReview)
		protected.Post("/api/projects/{projectID}/reviews/upload-file", a.uploadSingleReview)
		protected.Post("/api/projects/{projectID}/reviews/paste", a.pasteReview)
		protected.Post("/api/projects/{projectID}/reviews/git", a.gitReview)
		protected.Get("/api/reviews/{reviewID}", a.getReview)
		protected.Get("/api/reviews/{reviewID}/findings", a.listFindings)
		protected.Get("/api/reviews/{reviewID}/files", a.listScannedFiles)
		protected.Get("/api/reviews/{reviewID}/files/{fileID}", a.getScannedFile)
	})
	return router
}

func (a *App) cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if a.isAllowedOrigin(origin) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Credentials", "true")
		}
		w.Header().Set("Vary", "Origin")
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Accept, X-Requested-With, X-Hub-Signature-256, X-GitHub-Event, X-GitHub-Delivery")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (a *App) isAllowedOrigin(origin string) bool {
	if origin == "" {
		return false
	}
	for _, allowed := range a.cfg.CORSOrigins {
		if allowed == "*" || allowed == origin {
			return true
		}
	}
	for _, prefix := range []string{"http://localhost:", "http://127.0.0.1:", "http://[::1]:", "https://localhost:", "https://127.0.0.1:", "https://[::1]:"} {
		if strings.HasPrefix(origin, prefix) {
			return true
		}
	}
	return false
}

func (a *App) health(w http.ResponseWriter, r *http.Request) {
	if err := a.db.Ping(r.Context()); err != nil {
		respond.Error(w, 503, "database unavailable")
		return
	}
	respond.JSON(w, 200, map[string]string{"status": "ok"})
}

type credentials struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (a *App) register(w http.ResponseWriter, r *http.Request) {
	var input credentials
	if respond.DecodeJSON(r, &input) != nil || strings.TrimSpace(input.Name) == "" || !strings.Contains(input.Email, "@") || len(input.Password) < 8 {
		respond.Error(w, 400, "name, valid email and password of at least 8 characters are required")
		return
	}
	hash, err := auth.HashPassword(input.Password)
	if err != nil {
		respond.Error(w, 500, "password processing failed")
		return
	}
	var user models.User
	err = a.db.QueryRow(r.Context(), `INSERT INTO users(name,email,password_hash) VALUES($1,LOWER($2),$3) RETURNING id,name,email,role,created_at`, input.Name, input.Email, hash).Scan(&user.ID, &user.Name, &user.Email, &user.Role, &user.CreatedAt)
	if err != nil {
		respond.Error(w, 409, "email already registered")
		return
	}
	token, _ := auth.CreateToken(user.ID, a.cfg.JWTSecret)
	respond.JSON(w, 201, map[string]any{"token": token, "user": user})
}

func (a *App) login(w http.ResponseWriter, r *http.Request) {
	var input credentials
	if respond.DecodeJSON(r, &input) != nil {
		respond.Error(w, 400, "invalid request")
		return
	}
	var user models.User
	var hash string
	err := a.db.QueryRow(r.Context(), `SELECT id,name,email,role,created_at,password_hash FROM users WHERE email=LOWER($1)`, input.Email).Scan(&user.ID, &user.Name, &user.Email, &user.Role, &user.CreatedAt, &hash)
	if err != nil || !auth.CheckPassword(hash, input.Password) {
		respond.Error(w, 401, "invalid email or password")
		return
	}
	token, _ := auth.CreateToken(user.ID, a.cfg.JWTSecret)
	respond.JSON(w, 200, map[string]any{"token": token, "user": user})
}

func (a *App) me(w http.ResponseWriter, r *http.Request) {
	var user models.User
	err := a.db.QueryRow(r.Context(), `SELECT id,name,email,role,created_at FROM users WHERE id=$1`, auth.UserID(r.Context())).Scan(&user.ID, &user.Name, &user.Email, &user.Role, &user.CreatedAt)
	if err != nil {
		respond.Error(w, 404, "user not found")
		return
	}
	respond.JSON(w, 200, user)
}

func (a *App) createProject(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if respond.DecodeJSON(r, &input) != nil || strings.TrimSpace(input.Name) == "" {
		respond.Error(w, 400, "project name is required")
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		respond.Error(w, 500, "could not create project")
		return
	}
	defer tx.Rollback(r.Context())

	var project models.Project
	err = tx.QueryRow(r.Context(), `INSERT INTO projects(owner_id,name,description) VALUES($1,$2,$3) RETURNING id,owner_id,name,description,created_at`, auth.UserID(r.Context()), input.Name, input.Description).Scan(&project.ID, &project.OwnerID, &project.Name, &project.Description, &project.CreatedAt)
	if err != nil {
		respond.Error(w, 500, "could not create project")
		return
	}
	if _, err := tx.Exec(r.Context(), `INSERT INTO project_members(project_id,user_id,member_role) VALUES($1,$2,'owner') ON CONFLICT DO NOTHING`, project.ID, project.OwnerID); err != nil {
		respond.Error(w, 500, "could not create project membership")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		respond.Error(w, 500, "could not create project")
		return
	}
	project.CanDelete = true
	respond.JSON(w, 201, project)
}

func (a *App) listProjects(w http.ResponseWriter, r *http.Request) {
	rows, err := a.db.Query(r.Context(), `SELECT p.id,p.owner_id,p.name,p.description,p.repository_url,p.repository_branch,p.created_at FROM projects p WHERE p.owner_id=$1 OR EXISTS(SELECT 1 FROM project_members m WHERE m.project_id=p.id AND m.user_id=$1) ORDER BY p.created_at DESC`, auth.UserID(r.Context()))
	if err != nil {
		respond.Error(w, 500, "could not load projects")
		return
	}
	defer rows.Close()
	result := []models.Project{}
	for rows.Next() {
		var item models.Project
		var repositoryURL, repositoryBranch *string
		if err := rows.Scan(&item.ID, &item.OwnerID, &item.Name, &item.Description, &repositoryURL, &repositoryBranch, &item.CreatedAt); err != nil {
			respond.Error(w, 500, "could not load projects")
			return
		}
		if repositoryURL != nil {
			item.RepositoryURL = a.decryptStoredValue(*repositoryURL)
		}
		if repositoryBranch != nil {
			item.RepositoryBranch = a.decryptStoredValue(*repositoryBranch)
		}
		item.CanDelete = item.OwnerID == auth.UserID(r.Context())
		result = append(result, item)
	}
	respond.JSON(w, 200, result)
}

func (a *App) getProject(w http.ResponseWriter, r *http.Request) {
	projectID := chi.URLParam(r, "projectID")
	if !a.isMember(r, projectID) {
		respond.Error(w, 403, "forbidden")
		return
	}

	var project models.Project
	var repositoryURL, repositoryBranch *string
	err := a.db.QueryRow(r.Context(), `SELECT id,owner_id,name,description,repository_url,repository_branch,created_at FROM projects WHERE id=$1`, projectID).
		Scan(&project.ID, &project.OwnerID, &project.Name, &project.Description, &repositoryURL, &repositoryBranch, &project.CreatedAt)
	if err != nil {
		respond.Error(w, 404, "project not found")
		return
	}
	if repositoryURL != nil {
		project.RepositoryURL = a.decryptStoredValue(*repositoryURL)
	}
	if repositoryBranch != nil {
		project.RepositoryBranch = a.decryptStoredValue(*repositoryBranch)
	}
	project.CanDelete = project.OwnerID == auth.UserID(r.Context())
	respond.JSON(w, 200, project)
}

func (a *App) deleteProject(w http.ResponseWriter, r *http.Request) {
	projectID := chi.URLParam(r, "projectID")
	userID := auth.UserID(r.Context())
	var ownerID string
	if err := a.db.QueryRow(r.Context(), `SELECT owner_id FROM projects WHERE id=$1`, projectID).Scan(&ownerID); err != nil {
		respond.Error(w, 404, "project not found")
		return
	}
	if ownerID != userID {
		respond.Error(w, 403, "only the project owner can delete this project")
		return
	}
	var activeReviews bool
	if err := a.db.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM reviews WHERE project_id=$1 AND status IN ('queued','running'))`, projectID).Scan(&activeReviews); err != nil {
		respond.Error(w, 500, "could not check active reviews")
		return
	}
	if activeReviews {
		respond.Error(w, 409, "wait for active reviews to finish before deleting this project")
		return
	}
	if _, err := a.db.Exec(r.Context(), `DELETE FROM projects WHERE id=$1 AND owner_id=$2`, projectID, userID); err != nil {
		respond.Error(w, 500, "could not delete project")
		return
	}
	if err := a.reviews.DeleteProjectWorkspace(projectID); err != nil {
		respond.Error(w, 500, "project was deleted, but its files could not be removed")
		return
	}
	respond.JSON(w, 200, map[string]string{"status": "deleted"})
}

func (a *App) pullProjectRepository(w http.ResponseWriter, r *http.Request) {
	projectID := chi.URLParam(r, "projectID")
	if !a.isMember(r, projectID) {
		respond.Error(w, 403, "forbidden")
		return
	}

	var repositoryURL, repositoryBranch *string
	err := a.db.QueryRow(r.Context(), `SELECT repository_url,repository_branch FROM projects WHERE id=$1`, projectID).
		Scan(&repositoryURL, &repositoryBranch)
	if err != nil || repositoryURL == nil || repositoryBranch == nil {
		respond.Error(w, 400, "this project is not linked to a Git repository")
		return
	}
	branch := a.decryptStoredValue(*repositoryBranch)
	if err := a.reviews.PullRepository(projectID, branch); err != nil {
		respond.Error(w, 502, err.Error())
		return
	}
	respond.JSON(w, 200, map[string]string{"status": "pulled", "branch": branch})
}

func (a *App) pushProjectRepository(w http.ResponseWriter, r *http.Request) {
	projectID := chi.URLParam(r, "projectID")
	if !a.isMember(r, projectID) {
		respond.Error(w, 403, "forbidden")
		return
	}

	var input struct {
		Branch       string `json:"branch"`
		CreateBranch bool   `json:"createBranch"`
	}
	if respond.DecodeJSON(r, &input) != nil {
		respond.Error(w, 400, "invalid request")
		return
	}
	var repositoryURL *string
	if err := a.db.QueryRow(r.Context(), `SELECT repository_url FROM projects WHERE id=$1`, projectID).Scan(&repositoryURL); err != nil || repositoryURL == nil {
		respond.Error(w, 400, "this project is not linked to a Git repository")
		return
	}

	var authorName, authorEmail string
	if err := a.db.QueryRow(r.Context(), `SELECT name,email FROM users WHERE id=$1`, auth.UserID(r.Context())).Scan(&authorName, &authorEmail); err != nil {
		respond.Error(w, 500, "could not load the current user")
		return
	}
	branch, commit, err := a.reviews.PushRepository(projectID, input.Branch, input.CreateBranch, authorName, authorEmail)
	if err != nil {
		respond.Error(w, 502, err.Error())
		return
	}
	if _, err := a.db.Exec(r.Context(), `UPDATE projects SET repository_branch=$2 WHERE id=$1`, projectID, a.encryptStoredValue(branch)); err != nil {
		respond.Error(w, 500, "code was pushed, but the project branch could not be saved")
		return
	}
	respond.JSON(w, 200, map[string]string{"status": "pushed", "branch": branch, "commit": commit})
}

func (a *App) listReviews(w http.ResponseWriter, r *http.Request) {
	projectID := chi.URLParam(r, "projectID")
	if !a.isMember(r, projectID) {
		respond.Error(w, 403, "forbidden")
		return
	}
	rows, err := a.db.Query(r.Context(), `SELECT id,project_id,requested_by,source_type,source_name,branch_name,commit_sha,status,summary,files_scanned,critical_count,high_count,medium_count,low_count,error_message,created_at,completed_at FROM reviews WHERE project_id=$1 ORDER BY created_at DESC`, projectID)
	if err != nil {
		respond.Error(w, 500, "could not load reviews")
		return
	}
	defer rows.Close()
	result := []models.Review{}
	var projectOwnerID string
	if err := a.db.QueryRow(r.Context(), `SELECT owner_id FROM projects WHERE id=$1`, projectID).Scan(&projectOwnerID); err != nil {
		respond.Error(w, 500, "could not load reviews")
		return
	}
	userID := auth.UserID(r.Context())
	for rows.Next() {
		var x models.Review
		if err := rows.Scan(&x.ID, &x.ProjectID, &x.RequestedBy, &x.SourceType, &x.SourceName, &x.BranchName, &x.CommitSHA, &x.Status, &x.Summary, &x.FilesScanned, &x.CriticalCount, &x.HighCount, &x.MediumCount, &x.LowCount, &x.ErrorMessage, &x.CreatedAt, &x.CompletedAt); err != nil {
			respond.Error(w, 500, "could not load reviews")
			return
		}
		x.SourceName = a.decryptStoredValue(x.SourceName)
		if x.BranchName != nil {
			branch := a.decryptStoredValue(*x.BranchName)
			x.BranchName = &branch
		}
		x.WorkspacePath = reviewWorkspacePath(x.ProjectID, x.ID, x.SourceType)
		x.CanDelete = x.RequestedBy == userID || projectOwnerID == userID
		result = append(result, x)
	}
	if err := rows.Err(); err != nil {
		respond.Error(w, 500, "could not load reviews")
		return
	}
	respond.JSON(w, 200, result)
}

func (a *App) deleteReview(w http.ResponseWriter, r *http.Request) {
	projectID := chi.URLParam(r, "projectID")
	reviewID := chi.URLParam(r, "reviewID")
	userID := auth.UserID(r.Context())
	if !a.isMember(r, projectID) {
		respond.Error(w, 403, "forbidden")
		return
	}
	var requestedBy, ownerID, sourceType, status string
	err := a.db.QueryRow(r.Context(), `SELECT r.requested_by,p.owner_id,r.source_type,r.status FROM reviews r JOIN projects p ON p.id=r.project_id WHERE r.id=$1 AND r.project_id=$2`, reviewID, projectID).
		Scan(&requestedBy, &ownerID, &sourceType, &status)
	if err != nil {
		respond.Error(w, 404, "review not found")
		return
	}
	if requestedBy != userID && ownerID != userID {
		respond.Error(w, 403, "only the review creator or project owner can delete this review")
		return
	}
	if status == "queued" || status == "running" {
		respond.Error(w, 409, "wait for the review to finish before deleting it")
		return
	}
	if _, err := a.db.Exec(r.Context(), `DELETE FROM reviews WHERE id=$1 AND project_id=$2`, reviewID, projectID); err != nil {
		respond.Error(w, 500, "could not delete review")
		return
	}
	if sourceType != "git" {
		if err := a.reviews.DeleteReviewWorkspace(projectID, reviewID); err != nil {
			respond.Error(w, 500, "review was deleted, but its files could not be removed")
			return
		}
	}
	respond.JSON(w, 200, map[string]string{"status": "deleted"})
}

func (a *App) uploadReview(w http.ResponseWriter, r *http.Request) {
	projectID := chi.URLParam(r, "projectID")
	if !a.isMember(r, projectID) {
		respond.Error(w, 403, "forbidden")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, a.cfg.MaxUploadMB*1024*1024)
	if err := r.ParseMultipartForm(a.cfg.MaxUploadMB * 1024 * 1024); err != nil {
		respond.Error(w, 400, "invalid or oversized upload")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		respond.Error(w, 400, "ZIP file is required")
		return
	}
	defer file.Close()
	if !strings.HasSuffix(strings.ToLower(header.Filename), ".zip") {
		respond.Error(w, 400, "only ZIP files are supported")
		return
	}
	reviewID := uuid.NewString()
	uploadDir := filepath.Join(a.cfg.WorkDir, "uploads")
	if err := os.MkdirAll(uploadDir, 0700); err != nil {
		respond.Error(w, 500, "could not prepare upload storage")
		return
	}
	zipPath := filepath.Join(uploadDir, reviewID+".zip")
	output, err := os.OpenFile(zipPath, os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		respond.Error(w, 500, "could not store upload")
		return
	}
	_, err = io.Copy(output, file)
	closeErr := output.Close()
	if err != nil {
		_ = os.Remove(zipPath)
		respond.Error(w, 500, "could not store upload")
		return
	}
	if closeErr != nil {
		_ = os.Remove(zipPath)
		respond.Error(w, 500, "could not store upload")
		return
	}
	_, err = a.db.Exec(r.Context(), `INSERT INTO reviews(id,project_id,requested_by,source_type,source_name) VALUES($1,$2,$3,'upload',$4)`, reviewID, projectID, auth.UserID(r.Context()), a.encryptStoredValue(header.Filename))
	if err != nil {
		_ = os.Remove(zipPath)
		respond.Error(w, 500, "could not create review")
		return
	}
	go func() { defer os.Remove(zipPath); a.reviews.ProcessUpload(reviewID, projectID, zipPath) }()
	respond.JSON(w, 202, map[string]string{"reviewId": reviewID, "status": "queued"})
}

func (a *App) uploadSingleReview(w http.ResponseWriter, r *http.Request) {
	projectID := chi.URLParam(r, "projectID")
	if !a.isMember(r, projectID) {
		respond.Error(w, 403, "forbidden")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, a.cfg.MaxUploadMB*1024*1024)
	if err := r.ParseMultipartForm(a.cfg.MaxUploadMB * 1024 * 1024); err != nil {
		respond.Error(w, 400, "invalid or oversized upload")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		respond.Error(w, 400, "source file is required")
		return
	}
	defer file.Close()
	if !isReviewableFilename(header.Filename) {
		respond.Error(w, 400, "only source code files are supported (.js, .ts, .tsx, .py, .go, .java, .cs, .sql, .yml, .yaml, .json, .sh, .txt)")
		return
	}
	reviewID := uuid.NewString()
	uploadDir := filepath.Join(a.cfg.WorkDir, "uploads")
	if err := os.MkdirAll(uploadDir, 0700); err != nil {
		respond.Error(w, 500, "could not prepare upload storage")
		return
	}
	tempPath := filepath.Join(uploadDir, reviewID+"-"+safeReviewFilename(header.Filename))
	output, err := os.OpenFile(tempPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		respond.Error(w, 500, "could not store upload")
		return
	}
	if _, err = io.Copy(output, file); err != nil {
		output.Close()
		_ = os.Remove(tempPath)
		respond.Error(w, 500, "could not store upload")
		return
	}
	if err := output.Close(); err != nil {
		_ = os.Remove(tempPath)
		respond.Error(w, 500, "could not store upload")
		return
	}
	_, err = a.db.Exec(r.Context(), `INSERT INTO reviews(id,project_id,requested_by,source_type,source_name) VALUES($1,$2,$3,'upload-file',$4)`, reviewID, projectID, auth.UserID(r.Context()), a.encryptStoredValue(header.Filename))
	if err != nil {
		_ = os.Remove(tempPath)
		respond.Error(w, 500, "could not create review")
		return
	}
	go func() {
		defer os.Remove(tempPath)
		a.reviews.ProcessSingleFile(reviewID, projectID, tempPath, header.Filename)
	}()
	respond.JSON(w, 202, map[string]string{"reviewId": reviewID, "status": "queued"})
}

func (a *App) pasteReview(w http.ResponseWriter, r *http.Request) {
	projectID := chi.URLParam(r, "projectID")
	if !a.isMember(r, projectID) {
		respond.Error(w, 403, "forbidden")
		return
	}
	var input struct {
		Filename string `json:"filename"`
		Language string `json:"language"`
		Code     string `json:"code"`
	}
	if respond.DecodeJSON(r, &input) != nil || strings.TrimSpace(input.Code) == "" {
		respond.Error(w, 400, "code text is required")
		return
	}
	filename := strings.TrimSpace(input.Filename)
	if filename == "" {
		filename = "pasted-code" + languageToExtension(input.Language)
	}
	if !isReviewableFilename(filename) {
		filename = strings.TrimSuffix(filename, filepath.Ext(filename)) + languageToExtension(input.Language)
	}
	if !isReviewableFilename(filename) {
		filename += ".txt"
	}
	reviewID := uuid.NewString()
	uploadDir := filepath.Join(a.cfg.WorkDir, "uploads")
	if err := os.MkdirAll(uploadDir, 0700); err != nil {
		respond.Error(w, 500, "could not prepare upload storage")
		return
	}
	tempPath := filepath.Join(uploadDir, reviewID+"-"+safeReviewFilename(filename))
	if err := os.WriteFile(tempPath, []byte(input.Code), 0600); err != nil {
		respond.Error(w, 500, "could not store pasted code")
		return
	}
	_, err := a.db.Exec(r.Context(), `INSERT INTO reviews(id,project_id,requested_by,source_type,source_name) VALUES($1,$2,$3,'paste',$4)`, reviewID, projectID, auth.UserID(r.Context()), a.encryptStoredValue(filename))
	if err != nil {
		_ = os.Remove(tempPath)
		respond.Error(w, 500, "could not create review")
		return
	}
	go func() {
		defer os.Remove(tempPath)
		a.reviews.ProcessSingleFile(reviewID, projectID, tempPath, filename)
	}()
	respond.JSON(w, 202, map[string]string{"reviewId": reviewID, "status": "queued"})
}

func (a *App) gitReview(w http.ResponseWriter, r *http.Request) {
	projectID := chi.URLParam(r, "projectID")
	if !a.isMember(r, projectID) {
		respond.Error(w, 403, "forbidden")
		return
	}
	var input struct {
		RepositoryURL       string `json:"repositoryUrl"`
		Branch              string `json:"branch"`
		FeatureRequirements string `json:"featureRequirements"`
		CommitMessage       string `json:"commitMessage"`
		AutoPush            bool   `json:"autoPush"`
	}
	if respond.DecodeJSON(r, &input) != nil {
		respond.Error(w, 400, "invalid request")
		return
	}
	input.RepositoryURL = strings.TrimSpace(input.RepositoryURL)
	if err := reviewservice.ValidateGitRepositoryURL(input.RepositoryURL); err != nil {
		respond.Error(w, 400, err.Error())
		return
	}
	input.Branch = strings.TrimSpace(input.Branch)
	if input.Branch == "" {
		input.Branch = "main"
	}
	if err := reviewservice.ValidateGitBranch(input.Branch); err != nil {
		respond.Error(w, 400, err.Error())
		return
	}
	var linkedRepository *string
	if err := a.db.QueryRow(r.Context(), `SELECT repository_url FROM projects WHERE id=$1`, projectID).Scan(&linkedRepository); err != nil {
		respond.Error(w, 404, "project not found")
		return
	}
	if linkedRepository != nil && a.decryptStoredValue(*linkedRepository) != input.RepositoryURL {
		respond.Error(w, 409, "this project is already linked to a different repository")
		return
	}
	if _, err := a.db.Exec(r.Context(), `UPDATE projects SET repository_url=$2,repository_branch=$3 WHERE id=$1`,
		projectID, a.encryptStoredValue(input.RepositoryURL), a.encryptStoredValue(input.Branch)); err != nil {
		respond.Error(w, 500, "could not save repository details")
		return
	}
	reviewID := uuid.NewString()
	_, err := a.db.Exec(r.Context(), `INSERT INTO reviews(id,project_id,requested_by,source_type,source_name,branch_name) VALUES($1,$2,$3,'git',$4,$5)`, reviewID, projectID, auth.UserID(r.Context()), a.encryptStoredValue(input.RepositoryURL), a.encryptStoredValue(input.Branch))
	if err != nil {
		respond.Error(w, 500, "could not create review")
		return
	}
	if strings.TrimSpace(input.FeatureRequirements) == "" {
		go a.reviews.ProcessGit(reviewID, projectID, input.RepositoryURL, input.Branch)
	} else {
		go a.reviews.ProcessGitFeature(reviewID, projectID, input.RepositoryURL, input.Branch, input.FeatureRequirements, input.CommitMessage, input.AutoPush)
	}
	respond.JSON(w, 202, map[string]string{"reviewId": reviewID, "status": "queued"})
}

func (a *App) getReview(w http.ResponseWriter, r *http.Request) {
	var x models.Review
	err := a.db.QueryRow(r.Context(), `SELECT id,project_id,requested_by,source_type,source_name,branch_name,commit_sha,status,summary,files_scanned,critical_count,high_count,medium_count,low_count,error_message,created_at,completed_at FROM reviews WHERE id=$1`, chi.URLParam(r, "reviewID")).Scan(&x.ID, &x.ProjectID, &x.RequestedBy, &x.SourceType, &x.SourceName, &x.BranchName, &x.CommitSHA, &x.Status, &x.Summary, &x.FilesScanned, &x.CriticalCount, &x.HighCount, &x.MediumCount, &x.LowCount, &x.ErrorMessage, &x.CreatedAt, &x.CompletedAt)
	if err != nil {
		respond.Error(w, 404, "review not found")
		return
	}
	if !a.isMember(r, x.ProjectID) {
		respond.Error(w, 403, "forbidden")
		return
	}
	var projectOwnerID string
	if err := a.db.QueryRow(r.Context(), `SELECT owner_id FROM projects WHERE id=$1`, x.ProjectID).Scan(&projectOwnerID); err != nil {
		respond.Error(w, 500, "could not load review permissions")
		return
	}
	userID := auth.UserID(r.Context())
	x.CanDelete = x.RequestedBy == userID || projectOwnerID == userID
	x.SourceName = a.decryptStoredValue(x.SourceName)
	if x.BranchName != nil {
		branch := a.decryptStoredValue(*x.BranchName)
		x.BranchName = &branch
	}
	x.WorkspacePath = reviewWorkspacePath(x.ProjectID, x.ID, x.SourceType)
	respond.JSON(w, 200, x)
}

func reviewWorkspacePath(projectID, reviewID, sourceType string) string {
	projectUUID, err := uuid.Parse(projectID)
	if err != nil {
		return ""
	}
	workspace := filepath.Join("projects", projectUUID.String())
	if sourceType == "git" {
		return filepath.ToSlash(filepath.Join(workspace, "repository"))
	}
	reviewUUID, err := uuid.Parse(reviewID)
	if err != nil {
		return ""
	}
	return filepath.ToSlash(filepath.Join(workspace, "reviews", reviewUUID.String(), "source"))
}

func (a *App) listFindings(w http.ResponseWriter, r *http.Request) {
	reviewID := chi.URLParam(r, "reviewID")
	var projectID string
	if a.db.QueryRow(r.Context(), `SELECT project_id FROM reviews WHERE id=$1`, reviewID).Scan(&projectID) != nil {
		respond.Error(w, 404, "review not found")
		return
	}
	if !a.isMember(r, projectID) {
		respond.Error(w, 403, "forbidden")
		return
	}
	rows, err := a.db.Query(r.Context(), `SELECT id,review_id,severity,category,rule_id,file_path,line_number,title,description,recommendation,code_excerpt,source,status,created_at FROM findings WHERE review_id=$1 ORDER BY CASE severity WHEN 'CRITICAL' THEN 1 WHEN 'HIGH' THEN 2 WHEN 'MEDIUM' THEN 3 WHEN 'LOW' THEN 4 ELSE 5 END,file_path,line_number`, reviewID)
	if err != nil {
		respond.Error(w, 500, "could not load findings")
		return
	}
	defer rows.Close()
	result := []models.Finding{}
	for rows.Next() {
		var x models.Finding
		_ = rows.Scan(&x.ID, &x.ReviewID, &x.Severity, &x.Category, &x.RuleID, &x.FilePath, &x.LineNumber, &x.Title, &x.Description, &x.Recommendation, &x.CodeExcerpt, &x.Source, &x.Status, &x.CreatedAt)
		result = append(result, x)
	}
	respond.JSON(w, 200, result)
}

func (a *App) listScannedFiles(w http.ResponseWriter, r *http.Request) {
	reviewID := chi.URLParam(r, "reviewID")
	var projectID, sourceType, status string
	var filesPersisted bool
	err := a.db.QueryRow(r.Context(), `SELECT project_id,source_type,status,files_persisted FROM reviews WHERE id=$1`, reviewID).
		Scan(&projectID, &sourceType, &status, &filesPersisted)
	if err != nil {
		respond.Error(w, 404, "review not found")
		return
	}
	if !a.isMember(r, projectID) {
		respond.Error(w, 403, "forbidden")
		return
	}
	if status != "completed" {
		respond.JSON(w, 200, []models.ScannedFile{})
		return
	}
	if !filesPersisted {
		if err := a.reviews.BackfillScannedFiles(r.Context(), reviewID, projectID, sourceType); err != nil {
			respond.Error(w, 500, "could not load scanned files from the saved review source")
			return
		}
	}

	rows, err := a.db.Query(r.Context(), `SELECT id,review_id,file_path,size_bytes FROM scanned_files WHERE review_id=$1 ORDER BY file_path`, reviewID)
	if err != nil {
		respond.Error(w, 500, "could not load scanned files")
		return
	}
	defer rows.Close()
	files := []models.ScannedFile{}
	for rows.Next() {
		var file models.ScannedFile
		if err := rows.Scan(&file.ID, &file.ReviewID, &file.FilePath, &file.SizeBytes); err != nil {
			respond.Error(w, 500, "could not load scanned files")
			return
		}
		files = append(files, file)
	}
	if err := rows.Err(); err != nil {
		respond.Error(w, 500, "could not load scanned files")
		return
	}
	respond.JSON(w, 200, files)
}

func (a *App) getScannedFile(w http.ResponseWriter, r *http.Request) {
	reviewID := chi.URLParam(r, "reviewID")
	var projectID, status string
	if err := a.db.QueryRow(r.Context(), `SELECT project_id,status FROM reviews WHERE id=$1`, reviewID).Scan(&projectID, &status); err != nil {
		respond.Error(w, 404, "review not found")
		return
	}
	if !a.isMember(r, projectID) {
		respond.Error(w, 403, "forbidden")
		return
	}
	if status != "completed" {
		respond.Error(w, 409, "review files are not available until scanning completes")
		return
	}

	var content []byte
	err := a.db.QueryRow(r.Context(), `SELECT content FROM scanned_files WHERE id=$1 AND review_id=$2`,
		chi.URLParam(r, "fileID"), reviewID).Scan(&content)
	if err != nil {
		respond.Error(w, 404, "scanned file not found")
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(content)
}

func (a *App) isMember(r *http.Request, projectID string) bool {
	var exists bool
	_ = a.db.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM projects p WHERE p.id=$1 AND (p.owner_id=$2 OR EXISTS(SELECT 1 FROM project_members m WHERE m.project_id=p.id AND m.user_id=$2)))`, projectID, auth.UserID(r.Context())).Scan(&exists)
	return exists
}

func isReviewableFilename(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	switch ext {
	case ".go", ".js", ".jsx", ".ts", ".tsx", ".py", ".java", ".cs", ".sql", ".yml", ".yaml", ".json", ".xml", ".tf", ".sh", ".txt":
		return true
	default:
		return false
	}
}

func safeReviewFilename(name string) string {
	base := filepath.Base(name)
	clean := strings.Map(func(r rune) rune {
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
	if clean == "" || clean == "." || clean == ".." {
		return "snippet.txt"
	}
	return clean
}

func languageToExtension(language string) string {
	switch strings.ToLower(strings.TrimSpace(language)) {
	case "javascript", "js":
		return ".js"
	case "typescript", "ts":
		return ".ts"
	case "jsx":
		return ".jsx"
	case "tsx":
		return ".tsx"
	case "python", "py":
		return ".py"
	case "go", "golang":
		return ".go"
	case "java":
		return ".java"
	case "csharp", "c#", "cs":
		return ".cs"
	case "sql":
		return ".sql"
	case "yaml", "yml":
		return ".yml"
	case "json":
		return ".json"
	case "shell", "bash", "sh":
		return ".sh"
	default:
		return ".txt"
	}
}

func (a *App) githubWebhook(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 2*1024*1024))
	if err != nil {
		respond.Error(w, 400, "invalid payload")
		return
	}
	if a.cfg.GitHubWebhookSecret == "" || !validSignature(body, r.Header.Get("X-Hub-Signature-256"), a.cfg.GitHubWebhookSecret) {
		respond.Error(w, 401, "invalid webhook signature")
		return
	}
	delivery := r.Header.Get("X-GitHub-Delivery")
	event := r.Header.Get("X-GitHub-Event")
	if delivery == "" {
		respond.Error(w, 400, "missing delivery id")
		return
	}
	tag, err := a.db.Exec(r.Context(), `INSERT INTO webhook_deliveries(delivery_id,event_name) VALUES($1,$2) ON CONFLICT DO NOTHING`, delivery, event)
	if err != nil {
		respond.Error(w, 500, "could not store delivery")
		return
	}
	if tag.RowsAffected() == 0 {
		respond.JSON(w, 200, map[string]string{"status": "duplicate"})
		return
	}
	var payload map[string]any
	_ = json.Unmarshal(body, &payload)
	respond.JSON(w, 202, map[string]string{"status": "accepted", "event": event, "message": "Webhook verified. Map the GitHub repository installation to a project before enabling automatic review creation."})
}
func validSignature(body []byte, signature, secret string) bool {
	if !strings.HasPrefix(signature, "sha256=") {
		return false
	}
	expected := hmac.New(sha256.New, []byte(secret))
	expected.Write(body)
	provided, err := hex.DecodeString(strings.TrimPrefix(signature, "sha256="))
	return err == nil && hmac.Equal(expected.Sum(nil), provided)
}
