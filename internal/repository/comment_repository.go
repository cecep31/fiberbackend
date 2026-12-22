package repository

import (
	"context"
	"errors"

	apperrors "fiberbackend/internal/apperror"
	"fiberbackend/internal/dto"
	"fiberbackend/internal/model"

	"gorm.io/gorm"
)

type CommentRepository interface {
	CreateComment(ctx context.Context, comment *model.PostComment) error
	GetCommentsByPostID(ctx context.Context, postID string) ([]*model.PostComment, error)
	GetCommentByID(ctx context.Context, id string) (*model.PostComment, error)
	GetCommentByPostAndID(ctx context.Context, postID string, id string) (*model.PostComment, error)
	UpdateComment(ctx context.Context, comment *model.PostComment) error
	// DeleteComment soft-deletes the comment and marks its pending reports
	// reviewed by actorID.
	DeleteComment(ctx context.Context, id, actorID string) error
	// SetCommentStatus moderates a live comment. Hiding it or marking it spam
	// also marks its pending reports reviewed; restoring leaves them pending.
	SetCommentStatus(ctx context.Context, id, status, moderatorID string) error
	// ListByPostOwner pages the live comments on every post of ownerID, newest
	// first, with User and Post loaded.
	ListByPostOwner(ctx context.Context, ownerID string, filter OwnerCommentFilter, limit, offset int) ([]*model.PostComment, int64, error)
	// CountByPostOwner counts the same comments per status; filter.Status is
	// ignored.
	CountByPostOwner(ctx context.Context, ownerID string, filter OwnerCommentFilter) (*dto.CommentStatusCounts, error)

	// CreateReport stores a report. A repeat report by the same user is
	// silently ignored.
	CreateReport(ctx context.Context, report *model.CommentReport) error
	// ListReports returns up to maxListedCommentReports reports of a comment,
	// pending ones first, then newest.
	ListReports(ctx context.Context, commentID string) ([]*model.CommentReport, error)
	// ResolveReports moves every pending report of a comment to status and
	// returns how many changed.
	ResolveReports(ctx context.Context, commentID, status, reviewerID string) (int64, error)
	// PendingReportSummaries summarizes the pending reports per comment;
	// comments without any are absent.
	PendingReportSummaries(ctx context.Context, commentIDs []string) (map[string]dto.CommentReportSummary, error)
}

type commentRepository struct {
	db *gorm.DB
}

func NewCommentRepository(db *gorm.DB) CommentRepository {
	return &commentRepository{
		db: db,
	}
}

func (r *commentRepository) CreateComment(ctx context.Context, comment *model.PostComment) error {
	return r.db.WithContext(ctx).Create(comment).Error
}

func (r *commentRepository) GetCommentsByPostID(ctx context.Context, postID string) ([]*model.PostComment, error) {
	var comments []*model.PostComment

	// Get all comments with user information
	if err := r.db.WithContext(ctx).
		Preload("User", preloadUserBrief).
		Where("post_id = ? AND status = ?", postID, model.CommentStatusVisible).
		Order("created_at DESC").
		Find(&comments).Error; err != nil {
		return nil, err
	}

	return comments, nil
}

func (r *commentRepository) GetCommentByID(ctx context.Context, id string) (*model.PostComment, error) {
	var comment model.PostComment
	if err := r.db.WithContext(ctx).
		Preload("User", preloadUserBrief).
		Where("id = ?", id).
		First(&comment).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperrors.ErrCommentNotFound
		}
		return nil, err
	}
	return &comment, nil
}

// GetCommentByPostAndID loads a comment only when it belongs to postID, so a
// comment cannot be reached through another post's URL. Post carries only the
// preloadPostSummary columns.
func (r *commentRepository) GetCommentByPostAndID(ctx context.Context, postID string, id string) (*model.PostComment, error) {
	var comment model.PostComment
	if err := r.db.WithContext(ctx).
		Preload("User", preloadUserBrief).
		Preload("Post", preloadPostSummary).
		Where("id = ? AND post_id = ?", id, postID).
		First(&comment).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperrors.ErrCommentNotFound
		}
		return nil, err
	}
	return &comment, nil
}

func (r *commentRepository) UpdateComment(ctx context.Context, comment *model.PostComment) error {
	// Only the text: saving the whole row would undo a status change made
	// since it was read.
	return r.db.WithContext(ctx).Model(&model.PostComment{}).
		Where("id = ?", comment.ID).
		Update("text", comment.Text).Error
}

func (r *commentRepository) DeleteComment(ctx context.Context, id, actorID string) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("id = ?", id).Delete(&model.PostComment{}).Error; err != nil {
			return err
		}
		_, err := resolvePendingReports(tx, id, model.CommentReportStatusReviewed, actorID)
		return err
	})
}
