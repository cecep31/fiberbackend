package handler

import (
	"errors"

	apperrors "fiberbackend/internal/apperror"
	"fiberbackend/internal/dto"
	"fiberbackend/internal/service"
	"fiberbackend/pkg/response"

	"github.com/gofiber/fiber/v3"
)

type PostReportHandler struct {
	reportService service.PostReportService
}

func NewPostReportHandler(reportService service.PostReportService) *PostReportHandler {
	return &PostReportHandler{reportService: reportService}
}

func (h *PostReportHandler) respondError(c fiber.Ctx, message string, err error) error {
	switch {
	case errors.Is(err, apperrors.ErrInvalidPostID), errors.Is(err, apperrors.ErrInvalidUserID),
		errors.Is(err, apperrors.ErrInvalidReportStatus), errors.Is(err, apperrors.ErrCannotReportOwnPost):
		return response.BadRequest(c, err.Error(), nil)
	case errors.Is(err, apperrors.ErrPostNotFound):
		return response.NotFound(c, "Post not found", err)
	case errors.Is(err, apperrors.ErrNoPendingReports), errors.Is(err, apperrors.ErrPostAlreadyHidden),
		errors.Is(err, apperrors.ErrPostNotHidden):
		return response.Conflict(c, message, err.Error())
	default:
		return response.InternalServerError(c, message, err)
	}
}

func (h *PostReportHandler) ReportPost(c fiber.Ctx) error {
	userID, ok := GetUserIDFromClaims(c)
	if !ok {
		return response.Unauthorized(c, "User authentication required")
	}

	var req dto.CreatePostReportRequest
	if err := c.Bind().Body(&req); err != nil {
		return response.BadRequest(c, "Invalid request payload", err)
	}
	if err := validate.Validate(&req); err != nil {
		return response.FromValidateError(c, err)
	}

	if err := h.reportService.ReportPost(c.Context(), c.Params("id"), userID, req); err != nil {
		return h.respondError(c, "Failed to report post", err)
	}
	// A repeat report by the same user also answers 201, so the response never
	// reveals whether the post was already reported.
	return response.Created(c, "Report submitted", nil)
}

func (h *PostReportHandler) ListReportedPosts(c fiber.Ctx) error {
	limit, offset := ParsePaginationParams(c, 20)
	groups, total, err := h.reportService.ListReportedPosts(c.Context(), c.Query("status"), limit, offset)
	if err != nil {
		return h.respondError(c, "Failed to fetch reported posts", err)
	}
	meta := response.CalculatePaginationMeta(total, offset, limit)
	return response.SuccessWithMeta(c, "Reported posts fetched successfully", groups, meta)
}

func (h *PostReportHandler) GetReportStats(c fiber.Ctx) error {
	stats, err := h.reportService.ReportStats(c.Context())
	if err != nil {
		return response.InternalServerError(c, "Failed to fetch report stats", err)
	}
	return response.Success(c, "Report stats fetched successfully", stats)
}

func (h *PostReportHandler) ListPostReports(c fiber.Ctx) error {
	limit, offset := ParsePaginationParams(c, 20)
	reports, total, err := h.reportService.ListPostReports(c.Context(), c.Params("id"), c.Query("status"), limit, offset)
	if err != nil {
		return h.respondError(c, "Failed to fetch post reports", err)
	}
	meta := response.CalculatePaginationMeta(total, offset, limit)
	return response.SuccessWithMeta(c, "Post reports fetched successfully", reports, meta)
}

func (h *PostReportHandler) ModeratePost(c fiber.Ctx) error {
	adminID, ok := GetUserIDFromClaims(c)
	if !ok {
		return response.Unauthorized(c, "User authentication required")
	}

	var req dto.ModeratePostRequest
	if err := c.Bind().Body(&req); err != nil {
		return response.BadRequest(c, "Invalid request payload", err)
	}
	if err := validate.Validate(&req); err != nil {
		return response.FromValidateError(c, err)
	}

	if err := h.reportService.ModeratePost(c.Context(), c.Params("id"), adminID, req); err != nil {
		return h.respondError(c, "Failed to moderate post", err)
	}
	return response.Success(c, "Moderation action applied", nil)
}

func (h *PostReportHandler) ListModerationActions(c fiber.Ctx) error {
	limit, offset := ParsePaginationParams(c, 20)
	actions, total, err := h.reportService.ListModerationActions(c.Context(), c.Params("id"), limit, offset)
	if err != nil {
		return h.respondError(c, "Failed to fetch moderation history", err)
	}
	meta := response.CalculatePaginationMeta(total, offset, limit)
	return response.SuccessWithMeta(c, "Moderation history fetched successfully", actions, meta)
}
