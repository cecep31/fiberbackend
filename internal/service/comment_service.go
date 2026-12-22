package service

import (
	"context"

	apperrors "fiberbackend/internal/apperror"
	"fiberbackend/internal/dto"
	"fiberbackend/internal/model"
	"fiberbackend/internal/repository"
)

type CommentService interface {
	CreateComment(ctx context.Context, postID string, req *dto.CreateCommentRequest, createdBy string) (*dto.CommentResponse, error)
	GetCommentsByPostID(ctx context.Context, postID string) ([]*dto.CommentResponse, error)
	GetCommentByID(ctx context.Context, id string) (*dto.CommentResponse, error)
	UpdateComment(ctx context.Context, postID string, id string, content string, userID string) (*dto.CommentResponse, error)
	DeleteComment(ctx context.Context, postID string, id string, userID string, isAdmin bool) error
	IsCommentAuthor(ctx context.Context, commentID string, userID string) error

	// SetCommentStatus hides, marks as spam or restores a comment. Like the
	// report methods below that take isAdmin, it is for the post's owner or a
	// super admin; anyone else gets ErrCommentNotOwned.
	SetCommentStatus(ctx context.Context, postID, id, status, userID string, isAdmin bool) (*dto.ManagedCommentResponse, error)
	// ListCommentsOnMyPosts pages the comments on every post of ownerID.
	ListCommentsOnMyPosts(ctx context.Context, ownerID string, q dto.MyPostCommentsQuery, limit, offset int) ([]*dto.ManagedCommentResponse, int64, error)
	// CountCommentsOnMyPosts counts them per status; q.Status is ignored.
	CountCommentsOnMyPosts(ctx context.Context, ownerID string, q dto.MyPostCommentsQuery) (*dto.CommentStatusCounts, error)
	// ReportComment reports a visible comment. A repeat report by the same
	// user is accepted and ignored.
	ReportComment(ctx context.Context, postID, id, reporterID string, req dto.CreateCommentReportRequest) error
	ListCommentReports(ctx context.Context, postID, id, userID string, isAdmin bool) ([]*dto.CommentReportResponse, error)
	// ResolveCommentReports settles every pending report of a comment, or
	// returns ErrCommentNoPendingReports.
	ResolveCommentReports(ctx context.Context, postID, id, status, userID string, isAdmin bool) (*dto.ResolvedCommentReports, error)
}

type commentService struct {
	commentRepo         repository.CommentRepository
	postRepo            repository.PostRepository
	notificationService NotificationService
}

func NewCommentService(commentRepo repository.CommentRepository, postRepo repository.PostRepository, notificationService NotificationService) CommentService {
	return &commentService{
		commentRepo:         commentRepo,
		postRepo:            postRepo,
		notificationService: notificationService,
	}
}

func (s *commentService) CreateComment(ctx context.Context, postID string, req *dto.CreateCommentRequest, createdBy string) (*dto.CommentResponse, error) {
	if err := rejectSpamText(req.Text); err != nil {
		return nil, err
	}

	post, err := s.postRepo.GetPostByID(ctx, postID)
	if err != nil {
		return nil, apperrors.ErrPostNotFound
	}
	if err := ensurePostInteractable(post); err != nil {
		return nil, err
	}

	comment := &model.PostComment{
		PostID:    postID,
		Text:      req.Text,
		CreatedBy: createdBy,
	}

	if err := s.commentRepo.CreateComment(ctx, comment); err != nil {
		return nil, err
	}

	created, err := s.commentRepo.GetCommentByID(ctx, comment.ID)
	if err != nil {
		return nil, err
	}

	if s.notificationService != nil && post.CreatedBy != nil && *post.CreatedBy != createdBy {
		message := "Someone commented on your post"
		title := "New comment"
		_, _ = s.notificationService.CreateNotification(ctx, &dto.CreateNotificationRequest{
			UserID:  *post.CreatedBy,
			Type:    "comment",
			Title:   title,
			Message: &message,
			Data: map[string]any{
				"post_id":    postID,
				"comment_id": created.ID,
				"actor_id":   createdBy,
			},
		})
	}

	return dto.CommentToResponse(created), nil
}

func (s *commentService) GetCommentsByPostID(ctx context.Context, postID string) ([]*dto.CommentResponse, error) {
	post, err := s.postRepo.GetPostByID(ctx, postID)
	if err != nil {
		return nil, apperrors.ErrPostNotFound
	}
	if err := ensurePostInteractable(post); err != nil {
		return nil, err
	}

	comments, err := s.commentRepo.GetCommentsByPostID(ctx, postID)
	if err != nil {
		return nil, err
	}

	responses := make([]*dto.CommentResponse, len(comments))
	for i, comment := range comments {
		responses[i] = dto.CommentToResponse(comment)
	}

	return responses, nil
}

func (s *commentService) GetCommentByID(ctx context.Context, id string) (*dto.CommentResponse, error) {
	comment, err := s.commentRepo.GetCommentByID(ctx, id)
	if err != nil {
		return nil, err
	}
	return dto.CommentToResponse(comment), nil
}

// UpdateComment edits a comment of postID. The lookup is scoped to the post in
// the path: a comment of another post is reported as ErrCommentNotFound (404)
// before ownership is checked.
func (s *commentService) UpdateComment(ctx context.Context, postID string, id string, text string, userID string) (*dto.CommentResponse, error) {
	if err := rejectSpamText(text); err != nil {
		return nil, err
	}

	comment, err := s.commentRepo.GetCommentByPostAndID(ctx, postID, id)
	if err != nil {
		return nil, err
	}

	if comment.CreatedBy != userID {
		return nil, apperrors.ErrCommentNotOwned
	}

	comment.Text = text
	if err := s.commentRepo.UpdateComment(ctx, comment); err != nil {
		return nil, err
	}

	updated, err := s.commentRepo.GetCommentByID(ctx, id)
	if err != nil {
		return nil, err
	}

	return dto.CommentToResponse(updated), nil
}

// DeleteComment deletes a comment of postID (a comment of another post is
// ErrCommentNotFound). Its author and the post's owner may delete it; isAdmin
// lets a super admin delete any comment (moderation).
func (s *commentService) DeleteComment(ctx context.Context, postID string, id string, userID string, isAdmin bool) error {
	comment, err := s.commentRepo.GetCommentByPostAndID(ctx, postID, id)
	if err != nil {
		return err
	}

	if !isAdmin && comment.CreatedBy != userID && !ownsCommentedPost(comment, userID) {
		return apperrors.ErrCommentNotOwned
	}

	return s.commentRepo.DeleteComment(ctx, id, userID)
}

func (s *commentService) IsCommentAuthor(ctx context.Context, commentID string, userID string) error {
	comment, err := s.commentRepo.GetCommentByID(ctx, commentID)
	if err != nil {
		return err
	}
	if comment.CreatedBy != userID {
		return apperrors.ErrNotAuthor
	}
	return nil
}
