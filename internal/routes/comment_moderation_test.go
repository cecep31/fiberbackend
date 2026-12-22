package routes

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"fiberbackend/config"
	apperrors "fiberbackend/internal/apperror"
	"fiberbackend/internal/dto"
	"fiberbackend/internal/handler"
	"fiberbackend/internal/middleware"
	"fiberbackend/internal/model"
	"fiberbackend/internal/repository"
	"fiberbackend/internal/service"

	"github.com/gofiber/fiber/v3"
	"github.com/golang-jwt/jwt/v5"
)

const (
	validPostID  = "0190a000-0000-7000-8000-0000000000f1"
	modOwnerID   = "0190a000-0000-7000-8000-00000000000a"
	modAuthorID  = "0190a000-0000-7000-8000-00000000000b"
	modReaderID  = "0190a000-0000-7000-8000-00000000000c"
	modAdminID   = "0190a000-0000-7000-8000-00000000000d"
	modCommentID = "0190a000-0000-7000-8000-0000000000c1"
)

const testJWTSecret = "test-secret-test-secret-test-secret-1234"

// onlyAdmin is a UserService that only answers who the super admin is.
type onlyAdmin struct {
	service.UserService
	id string
}

func (a onlyAdmin) GetAdminByID(_ context.Context, userID string, _ bool) (*dto.UserResponse, error) {
	admin := userID == a.id
	return &dto.UserResponse{ID: userID, IsSuperAdmin: &admin}, nil
}

// commentRepoStub panics on any call that a test did not stub, which proves
// that refused requests never reach the repository.
type commentRepoStub struct {
	repository.CommentRepository
	getCommentByIDFn func(ctx context.Context, id string) (*model.PostComment, error)
	deleteCommentFn  func(ctx context.Context, id string) error
	setStatusFn      func(ctx context.Context, id, status, moderatorID string) error
	listByOwnerFn    func(ctx context.Context, ownerID string, filter repository.OwnerCommentFilter, limit, offset int) ([]*model.PostComment, int64, error)
	countByOwnerFn   func(ctx context.Context, ownerID string, filter repository.OwnerCommentFilter) (*dto.CommentStatusCounts, error)
	createReportFn   func(ctx context.Context, report *model.CommentReport) error
	listReportsFn    func(ctx context.Context, commentID string) ([]*model.CommentReport, error)
	resolveReportsFn func(ctx context.Context, commentID, status, reviewerID string) (int64, error)
	summaries        map[string]dto.CommentReportSummary
}

func (m *commentRepoStub) GetCommentByPostAndID(ctx context.Context, postID, id string) (*model.PostComment, error) {
	comment, err := m.getCommentByIDFn(ctx, id)
	if err == nil && comment.PostID != postID {
		return nil, apperrors.ErrCommentNotFound
	}
	return comment, err
}

func (m *commentRepoStub) DeleteComment(ctx context.Context, id, _ string) error {
	return m.deleteCommentFn(ctx, id)
}

func (m *commentRepoStub) SetCommentStatus(ctx context.Context, id, status, moderatorID string) error {
	return m.setStatusFn(ctx, id, status, moderatorID)
}

func (m *commentRepoStub) ListByPostOwner(ctx context.Context, ownerID string, filter repository.OwnerCommentFilter, limit, offset int) ([]*model.PostComment, int64, error) {
	return m.listByOwnerFn(ctx, ownerID, filter, limit, offset)
}

func (m *commentRepoStub) CountByPostOwner(ctx context.Context, ownerID string, filter repository.OwnerCommentFilter) (*dto.CommentStatusCounts, error) {
	return m.countByOwnerFn(ctx, ownerID, filter)
}

func (m *commentRepoStub) CreateReport(ctx context.Context, report *model.CommentReport) error {
	return m.createReportFn(ctx, report)
}

func (m *commentRepoStub) ListReports(ctx context.Context, commentID string) ([]*model.CommentReport, error) {
	return m.listReportsFn(ctx, commentID)
}

func (m *commentRepoStub) ResolveReports(ctx context.Context, commentID, status, reviewerID string) (int64, error) {
	return m.resolveReportsFn(ctx, commentID, status, reviewerID)
}

func (m *commentRepoStub) PendingReportSummaries(context.Context, []string) (map[string]dto.CommentReportSummary, error) {
	return m.summaries, nil
}

type postRepoStub struct{ repository.PostRepository }

func (postRepoStub) GetPostByID(_ context.Context, id string) (*model.Post, error) {
	return &model.Post{ID: id}, nil
}

// moderatedRepo serves one comment by modAuthorID on modOwnerID's post.
func moderatedRepo(status string) *commentRepoStub {
	owner, title, slug := modOwnerID, "My post", "my-post"
	return &commentRepoStub{
		getCommentByIDFn: func(ctx context.Context, id string) (*model.PostComment, error) {
			return &model.PostComment{
				ID: id, PostID: validPostID, CreatedBy: modAuthorID, Text: "buy followers", Status: status,
				Post: &model.Post{ID: validPostID, Title: &title, Slug: &slug, CreatedBy: &owner},
			}, nil
		},
	}
}

// serveComments drives one request, signed in as actorID, through the real
// post routes. Handlers other than the comment one must not be reached.
func serveComments(t *testing.T, repo *commentRepoStub, method, path, body, actorID string) (int, map[string]any) {
	t.Helper()
	conf := &config.Config{Auth: config.AuthConfig{JWTSecret: testJWTSecret}}
	r := &Routes{
		config:            conf,
		authMiddleware:    middleware.NewAuthMiddleware(conf, nil),
		commentHandler:    handler.NewCommentHandler(service.NewCommentService(repo, postRepoStub{}, nil), onlyAdmin{id: modAdminID}),
		postHandler:       &handler.PostHandler{},
		postLikeHandler:   &handler.PostLikeHandler{},
		postViewHandler:   &handler.PostViewHandler{},
		postReportHandler: &handler.PostReportHandler{},
	}
	app := fiber.New()
	r.setupPostRoutes(app.Group("/api"))

	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"user_id": actorID,
		"exp":     time.Now().Add(time.Hour).Unix(),
	}).SignedString([]byte(testJWTSecret))
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequestWithContext(context.Background(), method, "/api/posts"+path, strings.NewReader(body))
	req.Header.Set(fiber.HeaderContentType, fiber.MIMEApplicationJSON)
	req.Header.Set(fiber.HeaderAuthorization, "Bearer "+token)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	return resp.StatusCode, out
}

const modCommentPath = "/" + validPostID + "/comments/" + modCommentID

func TestDeleteComment_ByPostOwner(t *testing.T) {
	deleted := false
	repo := moderatedRepo(model.CommentStatusVisible)
	repo.deleteCommentFn = func(ctx context.Context, id string) error { deleted = true; return nil }
	svc := service.NewCommentService(repo, nil, nil)

	if err := svc.DeleteComment(context.Background(), validPostID, modCommentID, modReaderID, false); !errors.Is(err, apperrors.ErrCommentNotOwned) || deleted {
		t.Fatalf("stranger: err = %v, deleted = %v", err, deleted)
	}
	if err := svc.DeleteComment(context.Background(), validPostID, modCommentID, modOwnerID, false); err != nil || !deleted {
		t.Fatalf("post owner: err = %v, deleted = %v", err, deleted)
	}
}

func TestModeration_OnlyPostOwnerOrAdmin(t *testing.T) {
	routes := []struct{ method, path, body string }{
		{http.MethodPatch, modCommentPath + "/status", `{"status":"hidden"}`},
		{http.MethodGet, modCommentPath + "/reports", ""},
		{http.MethodPatch, modCommentPath + "/reports", `{"status":"dismissed"}`},
	}
	for _, r := range routes {
		for actor, want := range map[string]int{
			modOwnerID: http.StatusOK, modAdminID: http.StatusOK,
			modAuthorID: http.StatusForbidden, modReaderID: http.StatusForbidden,
		} {
			repo := moderatedRepo(model.CommentStatusVisible)
			if want == http.StatusOK { // refused callers must reach none of these
				repo.setStatusFn = func(ctx context.Context, id, status, moderatorID string) error {
					if id != modCommentID || status != model.CommentStatusHidden || moderatorID != actor {
						t.Errorf("SetCommentStatus(%s, %s, %s)", id, status, moderatorID)
					}
					return nil
				}
				repo.listReportsFn = func(ctx context.Context, commentID string) ([]*model.CommentReport, error) {
					reporter := modReaderID
					return []*model.CommentReport{{ID: "r1", CommentID: commentID, ReporterID: &reporter, Reason: "spam", Status: "pending"}}, nil
				}
				repo.resolveReportsFn = func(ctx context.Context, commentID, status, reviewerID string) (int64, error) {
					if status != model.CommentReportStatusDismissed || reviewerID != actor {
						t.Errorf("ResolveReports(%s, %s)", status, reviewerID)
					}
					return 2, nil
				}
			}
			code, out := serveComments(t, repo, r.method, r.path, r.body, actor)
			if code != want {
				t.Errorf("%s %s by %s: got %d %v, want %d", r.method, r.path, actor, code, out, want)
			}
			if raw, _ := json.Marshal(out); strings.Contains(string(raw), "reporter") {
				t.Errorf("reporter disclosed: %s", raw)
			}
		}
	}
}

func TestResolveCommentReports_NothingPending(t *testing.T) {
	repo := moderatedRepo(model.CommentStatusVisible)
	repo.resolveReportsFn = func(ctx context.Context, commentID, status, reviewerID string) (int64, error) { return 0, nil }
	code, out := serveComments(t, repo, http.MethodPatch, modCommentPath+"/reports", `{"status":"reviewed"}`, modOwnerID)
	if code != http.StatusConflict || out["error"] != "comment has no pending reports" {
		t.Fatalf("got %d %v", code, out)
	}
}

func TestReportComment(t *testing.T) {
	tests := []struct {
		name, status, actor, body string
		want                      int
	}{
		{"reader", model.CommentStatusVisible, modReaderID, `{"reason":"spam","details":"  "}`, http.StatusCreated},
		{"own comment", model.CommentStatusVisible, modAuthorID, `{"reason":"spam"}`, http.StatusBadRequest},
		{"hidden comment", model.CommentStatusHidden, modReaderID, `{"reason":"spam"}`, http.StatusNotFound},
		{"spam comment", model.CommentStatusSpam, modReaderID, `{"reason":"spam"}`, http.StatusNotFound},
		{"missing reason", model.CommentStatusVisible, modReaderID, `{}`, http.StatusUnprocessableEntity},
		{"unknown reason", model.CommentStatusVisible, modReaderID, `{"reason":"boring"}`, http.StatusUnprocessableEntity},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stored *model.CommentReport
			repo := moderatedRepo(tt.status)
			repo.createReportFn = func(ctx context.Context, report *model.CommentReport) error { stored = report; return nil }
			code, out := serveComments(t, repo, http.MethodPost, modCommentPath+"/reports", tt.body, tt.actor)
			if code != tt.want || (stored != nil) != (tt.want == http.StatusCreated) {
				t.Fatalf("got %d %v, stored %+v", code, out, stored)
			}
			if stored != nil && (stored.Details != nil || *stored.ReporterID != tt.actor || stored.Status != model.CommentReportStatusPending) {
				t.Fatalf("unexpected report %+v", stored)
			}
		})
	}
}

func TestCommentModeration_RejectsBadInput(t *testing.T) {
	tests := []struct {
		method, path, body string
		want               int
	}{
		{http.MethodPatch, "/nope/comments/" + modCommentID + "/status", `{"status":"hidden"}`, http.StatusBadRequest},
		{http.MethodPatch, "/" + validPostID + "/comments/nope/status", `{"status":"hidden"}`, http.StatusBadRequest},
		{http.MethodPatch, modCommentPath + "/status", `{"status":"deleted"}`, http.StatusUnprocessableEntity},
		{http.MethodPatch, modCommentPath + "/reports", `{"status":"pending"}`, http.StatusUnprocessableEntity},
		{http.MethodGet, "/me/comments?status=deleted", "", http.StatusUnprocessableEntity},
		{http.MethodGet, "/me/comments?post_id=nope", "", http.StatusUnprocessableEntity},
		{http.MethodGet, "/me/comments/counts?search=" + strings.Repeat("a", 201), "", http.StatusUnprocessableEntity},
	}
	for _, tt := range tests {
		if code, out := serveComments(t, moderatedRepo(model.CommentStatusVisible), tt.method, tt.path, tt.body, modOwnerID); code != tt.want {
			t.Errorf("%s %s: got %d %v, want %d", tt.method, tt.path, code, out, tt.want)
		}
	}
}

func TestCommentsOnMyPosts(t *testing.T) {
	repo := moderatedRepo(model.CommentStatusHidden)
	repo.summaries = map[string]dto.CommentReportSummary{"c1": {Pending: 3, Reasons: []string{"spam", "other"}}}
	repo.listByOwnerFn = func(ctx context.Context, ownerID string, filter repository.OwnerCommentFilter, limit, offset int) ([]*model.PostComment, int64, error) {
		if ownerID != modOwnerID || filter != (repository.OwnerCommentFilter{PostID: validPostID, Search: "buy now"}) || limit != 20 || offset != 40 {
			t.Errorf("ListByPostOwner(%s, %+v, %d, %d)", ownerID, filter, limit, offset)
		}
		slug := "my-post"
		return []*model.PostComment{
			{ID: "c1", Status: model.CommentStatusHidden, Post: &model.Post{ID: validPostID, Slug: &slug}},
			{ID: "c2", Status: model.CommentStatusVisible},
		}, 42, nil
	}
	code, out := serveComments(t, repo, http.MethodGet, "/me/comments?status=all&offset=40&search=+buy+now+&post_id="+validPostID, "", modOwnerID)
	if code != http.StatusOK {
		t.Fatalf("got %d %v", code, out)
	}
	raw, _ := json.Marshal(out["data"])
	for _, want := range []string{
		`"id":"c1"`, `"status":"hidden"`, `"slug":"my-post"`,
		`"reports":{"pending":3,"reasons":["spam","other"]}`, `"reports":{"pending":0,"reasons":[]}`,
	} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("missing %s in %s", want, raw)
		}
	}
	if meta, _ := out["meta"].(map[string]any); meta["total_items"] != float64(42) {
		t.Errorf("meta = %v", out["meta"])
	}

	repo.countByOwnerFn = func(ctx context.Context, ownerID string, filter repository.OwnerCommentFilter) (*dto.CommentStatusCounts, error) {
		return &dto.CommentStatusCounts{All: 7, Visible: 5, Spam: 2, Reported: 1}, nil
	}
	code, out = serveComments(t, repo, http.MethodGet, "/me/comments/counts", "", modOwnerID)
	raw, _ = json.Marshal(out["data"])
	if code != http.StatusOK || string(raw) != `{"all":7,"hidden":0,"reported":1,"spam":2,"visible":5}` {
		t.Fatalf("counts: got %d %s", code, raw)
	}
}
