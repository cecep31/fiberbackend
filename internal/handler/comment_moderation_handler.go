package handler

import (
	"fiberbackend/internal/dto"
	"fiberbackend/pkg/response"
	"fiberbackend/pkg/validator"

	"github.com/gofiber/fiber/v3"
)

// commentActionIDs reads what the /:id/comments/:comment_id moderation
// handlers share: both path IDs and the caller. When ok is false the error
// response has been written and the handler must return err.
func commentActionIDs(c fiber.Ctx) (postID, commentID, userID string, ok bool, err error) {
	postID = c.Params("id")
	if !validator.IsValidUUID(postID) {
		return "", "", "", false, response.BadRequest(c, "Invalid post ID", nil)
	}
	commentID = c.Params("comment_id")
	if !validator.IsValidUUID(commentID) {
		return "", "", "", false, response.BadRequest(c, "Invalid comment ID", nil)
	}
	userID, ok = GetUserIDFromClaims(c)
	if !ok {
		return "", "", "", false, response.Unauthorized(c, "User not authenticated")
	}
	return postID, commentID, userID, true, nil
}

func (h *CommentHandler) UpdateCommentStatus(c fiber.Ctx) error {
	postID, commentID, userID, ok, err := commentActionIDs(c)
	if !ok {
		return err
	}

	var req dto.UpdateCommentStatusRequest
	if err := c.Bind().Body(&req); err != nil {
		return response.BadRequest(c, "Invalid request payload", err)
	}
	if err := validate.Validate(&req); err != nil {
		return response.FromValidateError(c, err)
	}

	ctx := c.Context()
	comment, err := h.commentService.SetCommentStatus(ctx, postID, commentID, req.Status, userID, isSuperAdmin(ctx, h.userService, userID))
	if err != nil {
		return respondError(c, "Failed to update comment status", err)
	}
	return response.Success(c, "Comment status updated successfully", comment)
}

func myPostCommentsQuery(c fiber.Ctx) dto.MyPostCommentsQuery {
	return dto.MyPostCommentsQuery{
		PostID: c.Query("post_id"),
		Status: c.Query("status"),
		Search: c.Query("search"),
	}
}

// GetCommentsOnMyPosts lists the comments on the caller's posts, in every
// status unless filtered.
func (h *CommentHandler) GetCommentsOnMyPosts(c fiber.Ctx) error {
	userID, ok := GetUserIDFromClaims(c)
	if !ok {
		return response.Unauthorized(c, "User not authenticated")
	}
	query := myPostCommentsQuery(c)
	if err := validate.Validate(&query); err != nil {
		return response.FromValidateError(c, err)
	}

	limit, offset := ParsePaginationParams(c, 20)
	comments, total, err := h.commentService.ListCommentsOnMyPosts(c.Context(), userID, query, limit, offset)
	if err != nil {
		return respondError(c, "Comments fetched failed", err)
	}
	meta := response.CalculatePaginationMeta(total, offset, limit)
	return response.SuccessWithMeta(c, "Comments fetched successfully", comments, meta)
}

// GetCommentCountsOnMyPosts counts the same comments per status. It takes the
// listing's post_id and search filters.
func (h *CommentHandler) GetCommentCountsOnMyPosts(c fiber.Ctx) error {
	userID, ok := GetUserIDFromClaims(c)
	if !ok {
		return response.Unauthorized(c, "User not authenticated")
	}
	query := myPostCommentsQuery(c)
	if err := validate.Validate(&query); err != nil {
		return response.FromValidateError(c, err)
	}

	counts, err := h.commentService.CountCommentsOnMyPosts(c.Context(), userID, query)
	if err != nil {
		return respondError(c, "Comment counts fetched failed", err)
	}
	return response.Success(c, "Comment counts fetched successfully", counts)
}

func (h *CommentHandler) ReportComment(c fiber.Ctx) error {
	postID, commentID, userID, ok, err := commentActionIDs(c)
	if !ok {
		return err
	}

	var req dto.CreateCommentReportRequest
	if err := c.Bind().Body(&req); err != nil {
		return response.BadRequest(c, "Invalid request payload", err)
	}
	if err := validate.Validate(&req); err != nil {
		return response.FromValidateError(c, err)
	}

	if err := h.commentService.ReportComment(c.Context(), postID, commentID, userID, req); err != nil {
		return respondError(c, "Failed to report comment", err)
	}
	// A repeat report also answers 201, so the response never reveals whether
	// the comment was already reported.
	return response.Created(c, "Report submitted", nil)
}

func (h *CommentHandler) ListCommentReports(c fiber.Ctx) error {
	postID, commentID, userID, ok, err := commentActionIDs(c)
	if !ok {
		return err
	}

	ctx := c.Context()
	reports, err := h.commentService.ListCommentReports(ctx, postID, commentID, userID, isSuperAdmin(ctx, h.userService, userID))
	if err != nil {
		return respondError(c, "Failed to fetch comment reports", err)
	}
	return response.Success(c, "Comment reports fetched successfully", reports)
}

func (h *CommentHandler) ResolveCommentReports(c fiber.Ctx) error {
	postID, commentID, userID, ok, err := commentActionIDs(c)
	if !ok {
		return err
	}

	var req dto.ResolveCommentReportsRequest
	if err := c.Bind().Body(&req); err != nil {
		return response.BadRequest(c, "Invalid request payload", err)
	}
	if err := validate.Validate(&req); err != nil {
		return response.FromValidateError(c, err)
	}

	ctx := c.Context()
	resolved, err := h.commentService.ResolveCommentReports(ctx, postID, commentID, req.Status, userID, isSuperAdmin(ctx, h.userService, userID))
	if err != nil {
		return respondError(c, "Failed to resolve comment reports", err)
	}
	return response.Success(c, "Comment reports resolved successfully", resolved)
}
