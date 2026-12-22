package service

import (
	"context"
	apperrors "fiberbackend/internal/apperror"
	"fiberbackend/internal/dto"
	"fiberbackend/internal/model"
	"fiberbackend/internal/repository"
	"strings"
)

// ownsCommentedPost reports whether userID wrote the post the comment is on.
func ownsCommentedPost(comment *model.PostComment, userID string) bool {
	return comment.Post != nil && comment.Post.CreatedBy != nil && *comment.Post.CreatedBy == userID
}

// requireModerator checks that the live comment of postID exists and that
// userID may moderate it: the post's owner or a super admin. The comment's own
// author may not.
func (s *commentService) requireModerator(ctx context.Context, postID, id, userID string, isAdmin bool) error {
	comment, err := s.commentRepo.GetCommentByPostAndID(ctx, postID, id)
	if err != nil {
		return err
	}
	if !isAdmin && !ownsCommentedPost(comment, userID) {
		return apperrors.ErrCommentNotOwned
	}
	return nil
}

func (s *commentService) SetCommentStatus(ctx context.Context, postID, id, status, userID string, isAdmin bool) (*dto.ManagedCommentResponse, error) {
	if err := s.requireModerator(ctx, postID, id, userID, isAdmin); err != nil {
		return nil, err
	}
	if err := s.commentRepo.SetCommentStatus(ctx, id, status, userID); err != nil {
		return nil, err
	}

	updated, err := s.commentRepo.GetCommentByPostAndID(ctx, postID, id)
	if err != nil {
		return nil, err
	}
	summaries, err := s.commentRepo.PendingReportSummaries(ctx, []string{id})
	if err != nil {
		return nil, err
	}
	return dto.CommentToManagedResponse(updated, summaries[id]), nil
}

func ownerCommentFilter(q dto.MyPostCommentsQuery) repository.OwnerCommentFilter {
	f := repository.OwnerCommentFilter{PostID: q.PostID, Status: q.Status, Search: strings.TrimSpace(q.Search)}
	if f.Status == "all" {
		f.Status = ""
	}
	return f
}

func (s *commentService) ListCommentsOnMyPosts(ctx context.Context, ownerID string, q dto.MyPostCommentsQuery, limit, offset int) ([]*dto.ManagedCommentResponse, int64, error) {
	comments, total, err := s.commentRepo.ListByPostOwner(ctx, ownerID, ownerCommentFilter(q), limit, offset)
	if err != nil {
		return nil, 0, err
	}
	ids := make([]string, len(comments))
	for i, comment := range comments {
		ids[i] = comment.ID
	}
	summaries, err := s.commentRepo.PendingReportSummaries(ctx, ids)
	if err != nil {
		return nil, 0, err
	}

	out := make([]*dto.ManagedCommentResponse, len(comments))
	for i, comment := range comments {
		out[i] = dto.CommentToManagedResponse(comment, summaries[comment.ID])
	}
	return out, total, nil
}

func (s *commentService) CountCommentsOnMyPosts(ctx context.Context, ownerID string, q dto.MyPostCommentsQuery) (*dto.CommentStatusCounts, error) {
	return s.commentRepo.CountByPostOwner(ctx, ownerID, ownerCommentFilter(q))
}

func (s *commentService) ReportComment(ctx context.Context, postID, id, reporterID string, req dto.CreateCommentReportRequest) error {
	post, err := s.postRepo.GetPostByID(ctx, postID)
	if err != nil {
		return err
	}
	if err := ensurePostInteractable(post); err != nil {
		return err
	}

	comment, err := s.commentRepo.GetCommentByPostAndID(ctx, postID, id)
	if err != nil {
		return err
	}
	if comment.Status != model.CommentStatusVisible {
		return apperrors.ErrCommentNotFound
	}
	if comment.CreatedBy == reporterID {
		return apperrors.ErrCannotReportOwnComment
	}

	// Blank details carry no information; store them as NULL.
	details := req.Details
	if details != nil && strings.TrimSpace(*details) == "" {
		details = nil
	}
	return s.commentRepo.CreateReport(ctx, &model.CommentReport{
		CommentID:  id,
		ReporterID: &reporterID,
		Reason:     req.Reason,
		Details:    details,
		Status:     model.CommentReportStatusPending,
	})
}

func (s *commentService) ListCommentReports(ctx context.Context, postID, id, userID string, isAdmin bool) ([]*dto.CommentReportResponse, error) {
	if err := s.requireModerator(ctx, postID, id, userID, isAdmin); err != nil {
		return nil, err
	}
	reports, err := s.commentRepo.ListReports(ctx, id)
	if err != nil {
		return nil, err
	}
	out := make([]*dto.CommentReportResponse, len(reports))
	for i, report := range reports {
		out[i] = dto.CommentReportToResponse(report)
	}
	return out, nil
}

func (s *commentService) ResolveCommentReports(ctx context.Context, postID, id, status, userID string, isAdmin bool) (*dto.ResolvedCommentReports, error) {
	if err := s.requireModerator(ctx, postID, id, userID, isAdmin); err != nil {
		return nil, err
	}
	resolved, err := s.commentRepo.ResolveReports(ctx, id, status, userID)
	if err != nil {
		return nil, err
	}
	if resolved == 0 {
		return nil, apperrors.ErrCommentNoPendingReports
	}
	return &dto.ResolvedCommentReports{CommentID: id, Status: status, Resolved: resolved}, nil
}
