package handler

import (
	"context"
	"errors"
	"slices"
	"strings"

	apperrors "fiberbackend/internal/apperror"
	"fiberbackend/internal/dto"
	"fiberbackend/internal/service"
	"fiberbackend/pkg/response"

	"github.com/gofiber/fiber/v3"
)

// MsgAIArticleUnavailable is the 503 message when OpenRouter is not configured.
const MsgAIArticleUnavailable = "AI article generation is not available"

// Messages of the model list and model selection.
const (
	MsgAIModelsRetrieved   = "AI models retrieved successfully"
	MsgAIModelsFetchFailed = "Failed to fetch AI models"
	MsgAIInvalidModel      = "Invalid model"
)

type AIHandler struct {
	articleService service.ArticleGenerationService
}

func NewAIHandler(articleService service.ArticleGenerationService) *AIHandler {
	return &AIHandler{articleService: articleService}
}

// GenerateArticle streams an AI-written draft article as SSE: `ai_chunk`
// events, then exactly one of `ai_complete` ({content, model}) or `error`,
// then `data: [DONE]`. Nothing is persisted.
func (h *AIHandler) GenerateArticle(c fiber.Ctx) error {
	userID, ok := GetUserIDFromClaims(c)
	if !ok || userID == "" {
		return response.Unauthorized(c, "User not authenticated")
	}

	var req dto.GenerateArticleRequest
	if err := c.Bind().Body(&req); err != nil {
		return response.BadRequest(c, "Failed to generate article", err)
	}
	// The producer goroutine keeps these strings after the handler returns,
	// so detach them from fasthttp's recycled request buffer.
	req.Prompt = strings.Clone(strings.TrimSpace(req.Prompt))
	req.Tone = strings.Clone(strings.TrimSpace(req.Tone))
	req.Length = strings.Clone(strings.TrimSpace(req.Length))
	req.Title = strings.Clone(strings.TrimSpace(req.Title))
	req.Model = strings.Clone(strings.TrimSpace(req.Model))
	if err := validate.Validate(&req); err != nil {
		return response.FromValidateError(c, err)
	}

	if !h.articleService.Available() {
		return response.ServiceUnavailable(c, MsgAIArticleUnavailable)
	}

	if req.Model != "" && req.Model != h.articleService.DefaultModel() {
		models, err := h.articleService.ListModels(c.Context())
		if err != nil {
			return h.modelListError(c, err)
		}
		if !slices.ContainsFunc(models, func(m service.AIModel) bool { return m.ID == req.Model }) {
			return response.BadRequest(c, MsgAIInvalidModel, apperrors.ErrAIModelNotAvailable)
		}
	}

	// fiber's c.Context() is never cancelled, so the stream owns a
	// cancellable ctx; streamAIEvents cancels it when the writer ends
	// (including on client disconnect) to stop the upstream request.
	ctx, cancel := context.WithCancel(c.Context())
	chunks, complete, errCh, err := h.articleService.GenerateArticleStream(ctx, &req)
	if err != nil {
		cancel()
		if errors.Is(err, apperrors.ErrAIArticleGenerationUnavailable) {
			return response.ServiceUnavailable(c, MsgAIArticleUnavailable)
		}
		return response.InternalServerError(c, "Failed to generate article", err)
	}
	return streamAIEvents(c, cancel, nil, chunks, articleChunkEvent, complete, errCh, "article generation stream failed")
}

func articleChunkEvent(chunk string) map[string]any {
	return map[string]any{"type": "ai_chunk", "data": chunk}
}

// ListModels returns the text-output OpenRouter models a super admin can pick
// for article generation, plus the configured default model.
func (h *AIHandler) ListModels(c fiber.Ctx) error {
	userID, ok := GetUserIDFromClaims(c)
	if !ok || userID == "" {
		return response.Unauthorized(c, "User not authenticated")
	}
	if !h.articleService.Available() {
		return response.ServiceUnavailable(c, MsgAIArticleUnavailable)
	}

	models, err := h.articleService.ListModels(c.Context())
	if err != nil {
		return h.modelListError(c, err)
	}
	if models == nil {
		models = []service.AIModel{}
	}
	return response.Success(c, MsgAIModelsRetrieved, service.AIModelList{
		DefaultModel: h.articleService.DefaultModel(),
		Models:       models,
	})
}

// modelListError maps a ListModels error: unavailable -> 503, else 502.
func (h *AIHandler) modelListError(c fiber.Ctx, err error) error {
	if errors.Is(err, apperrors.ErrAIArticleGenerationUnavailable) {
		return response.ServiceUnavailable(c, MsgAIArticleUnavailable)
	}
	return response.BadGateway(c, MsgAIModelsFetchFailed, err)
}
