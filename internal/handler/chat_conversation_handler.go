package handler

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	apperrors "fiberbackend/internal/apperror"
	"fiberbackend/internal/dto"
	"fiberbackend/internal/platform/openrouter"
	"fiberbackend/internal/service"
	"fiberbackend/pkg/applog"
	"fiberbackend/pkg/response"
	"fiberbackend/pkg/validator"

	"github.com/gofiber/fiber/v3"
)

var chatLog = applog.Component("chat")

type ChatConversationHandler struct {
	chatConversationService service.ChatConversationService
}

func NewChatConversationHandler(chatConversationService service.ChatConversationService) *ChatConversationHandler {
	return &ChatConversationHandler{
		chatConversationService: chatConversationService,
	}
}

func (h *ChatConversationHandler) CreateConversation(c fiber.Ctx) error {
	var conversationReq dto.CreateChatConversationRequest
	if err := c.Bind().Body(&conversationReq); err != nil {
		return response.BadRequest(c, "Failed to create conversation", err)
	}

	if err := validate.Validate(&conversationReq); err != nil {
		return response.FromValidateError(c, err)
	}

	userID, ok := GetUserIDFromClaims(c)
	if !ok {
		return response.Unauthorized(c, "User not authenticated")
	}

	newConversation, err := h.chatConversationService.CreateConversation(c.Context(), userID, &conversationReq)
	if err != nil {
		return response.InternalServerError(c, "Failed to create conversation", err)
	}

	return response.Created(c, "Successfully created conversation", newConversation)
}

func (h *ChatConversationHandler) CreateConversationStream(c fiber.Ctx) error {
	var req dto.CreateChatConversationStreamRequest
	if err := c.Bind().Body(&req); err != nil {
		return response.BadRequest(c, "Failed to create conversation stream", err)
	}
	if err := validate.Validate(&req); err != nil {
		return response.FromValidateError(c, err)
	}

	userID, ok := GetUserIDFromClaims(c)
	if !ok {
		return response.Unauthorized(c, "User not authenticated")
	}

	// fiber's c.Context() is never cancelled, so the stream gets its own
	// cancellable ctx; streamChatEvents cancels it when the writer ends
	// (including on client disconnect) to stop the upstream request.
	ctx, cancel := context.WithCancel(c.Context())
	result, chunks, complete, errCh, err := h.chatConversationService.CreateConversationStream(ctx, userID, &req)
	if err != nil {
		cancel()
		return h.respondChatError(c, "Failed to create conversation stream", err)
	}
	if chunks == nil {
		cancel()
		return response.Created(c, "Message created successfully", []any{result.UserMessage})
	}
	return streamChatEvents(c, cancel, map[string]any{
		"type": "conversation_created",
		"data": map[string]any{
			"conversation_id": result.ConversationID,
			"user_message":    result.UserMessage,
		},
	}, chunks, complete, errCh)
}

func (h *ChatConversationHandler) GetConversation(c fiber.Ctx) error {
	id := c.Params("id")
	if !validator.IsValidUUID(id) {
		return response.BadRequest(c, MsgInvalidConversationID, nil)
	}

	userID, ok := GetUserIDFromClaims(c)
	if !ok {
		return response.Unauthorized(c, "User not authenticated")
	}

	conversation, err := h.chatConversationService.GetConversationByID(c.Context(), id, userID)
	if err != nil {
		return h.respondChatError(c, "Failed to get conversation", err)
	}

	return response.Success(c, "Successfully retrieved conversation", conversation)
}

func (h *ChatConversationHandler) GetConversations(c fiber.Ctx) error {
	limit, offset := ParsePaginationParams(c, 10)

	userID, ok := GetUserIDFromClaims(c)
	if !ok {
		return response.Unauthorized(c, "User not authenticated")
	}

	conversations, total, err := h.chatConversationService.GetUserConversations(c.Context(), userID, offset, limit)
	if err != nil {
		return h.respondChatError(c, "Failed to get conversations", err)
	}

	meta := response.CalculatePaginationMeta(total, offset, limit)
	return response.SuccessWithMeta(c, "Successfully retrieved conversations", conversations, meta)
}

func (h *ChatConversationHandler) UpdateConversation(c fiber.Ctx) error {
	id := c.Params("id")
	if !validator.IsValidUUID(id) {
		return response.BadRequest(c, MsgInvalidConversationID, nil)
	}
	var updateDTO dto.UpdateChatConversationRequest
	if err := c.Bind().Body(&updateDTO); err != nil {
		return response.BadRequest(c, "Failed to update conversation", err)
	}

	if err := validate.Validate(&updateDTO); err != nil {
		return response.FromValidateError(c, err)
	}

	userID, ok := GetUserIDFromClaims(c)
	if !ok {
		return response.Unauthorized(c, "User not authenticated")
	}

	updatedConversation, err := h.chatConversationService.UpdateConversation(c.Context(), id, userID, &updateDTO)
	if err != nil {
		return h.respondChatError(c, "Failed to update conversation", err)
	}

	return response.Success(c, "Conversation updated successfully", updatedConversation)
}

func (h *ChatConversationHandler) DeleteConversation(c fiber.Ctx) error {
	id := c.Params("id")
	if !validator.IsValidUUID(id) {
		return response.BadRequest(c, MsgInvalidConversationID, nil)
	}

	userID, ok := GetUserIDFromClaims(c)
	if !ok {
		return response.Unauthorized(c, "User not authenticated")
	}

	err := h.chatConversationService.DeleteConversation(c.Context(), id, userID)
	if err != nil {
		return h.respondChatError(c, "Failed to delete conversation", err)
	}

	return response.Success(c, "Successfully deleted conversation", nil)
}

func (h *ChatConversationHandler) CreateMessage(c fiber.Ctx) error {
	conversationID := c.Params("conversationId")
	if !validator.IsValidUUID(conversationID) {
		return response.BadRequest(c, MsgInvalidConversationID, nil)
	}

	userID, ok := GetUserIDFromClaims(c)
	if !ok {
		return response.Unauthorized(c, "User not authenticated")
	}

	var req dto.CreateChatMessageRequest
	if err := c.Bind().Body(&req); err != nil {
		return response.BadRequest(c, "Failed to create message", err)
	}
	if err := validate.Validate(&req); err != nil {
		return response.FromValidateError(c, err)
	}

	messages, err := h.chatConversationService.CreateMessage(c.Context(), userID, conversationID, &req)
	if err != nil {
		return h.respondChatError(c, "Failed to create message", err)
	}
	return response.Created(c, "Messages created successfully", messages)
}

func (h *ChatConversationHandler) CreateMessageStream(c fiber.Ctx) error {
	conversationID := c.Params("conversationId")
	if !validator.IsValidUUID(conversationID) {
		return response.BadRequest(c, MsgInvalidConversationID, nil)
	}

	userID, ok := GetUserIDFromClaims(c)
	if !ok {
		return response.Unauthorized(c, "User not authenticated")
	}

	var req dto.CreateChatMessageRequest
	if err := c.Bind().Body(&req); err != nil {
		return response.BadRequest(c, "Failed to create message stream", err)
	}
	if err := validate.Validate(&req); err != nil {
		return response.FromValidateError(c, err)
	}

	// See CreateConversationStream: the stream owns a cancellable ctx. The
	// producer goroutine keeps conversationID past this request (it may still
	// be unwinding after the writer returns), so detach it from fasthttp's
	// recycled buffer.
	ctx, cancel := context.WithCancel(c.Context())
	result, chunks, complete, errCh, err := h.chatConversationService.CreateStreamingMessage(ctx, userID, strings.Clone(conversationID), &req)
	if err != nil {
		cancel()
		return h.respondChatError(c, "Failed to create message stream", err)
	}
	if chunks == nil {
		cancel()
		return response.Created(c, "Message created successfully", []any{result.UserMessage})
	}
	return streamChatEvents(c, cancel, map[string]any{
		"type": "user_message",
		"data": result.UserMessage,
	}, chunks, complete, errCh)
}

func (h *ChatConversationHandler) GetMessages(c fiber.Ctx) error {
	conversationID := c.Params("conversationId")
	if !validator.IsValidUUID(conversationID) {
		return response.BadRequest(c, MsgInvalidConversationID, nil)
	}

	userID, ok := GetUserIDFromClaims(c)
	if !ok {
		return response.Unauthorized(c, "User not authenticated")
	}

	messages, err := h.chatConversationService.GetMessages(c.Context(), conversationID, userID)
	if err != nil {
		return h.respondChatError(c, "Failed to get messages", err)
	}
	return response.Success(c, "Messages fetched successfully", messages)
}

func (h *ChatConversationHandler) GetMessage(c fiber.Ctx) error {
	id := c.Params("messageId")
	if !validator.IsValidUUID(id) {
		return response.BadRequest(c, MsgInvalidMessageID, nil)
	}

	userID, ok := GetUserIDFromClaims(c)
	if !ok {
		return response.Unauthorized(c, "User not authenticated")
	}

	message, err := h.chatConversationService.GetMessage(c.Context(), id, userID)
	if err != nil {
		return h.respondChatError(c, "Failed to get message", err)
	}
	return response.Success(c, "Message fetched successfully", message)
}

func (h *ChatConversationHandler) DeleteMessage(c fiber.Ctx) error {
	id := c.Params("messageId")
	if !validator.IsValidUUID(id) {
		return response.BadRequest(c, MsgInvalidMessageID, nil)
	}

	userID, ok := GetUserIDFromClaims(c)
	if !ok {
		return response.Unauthorized(c, "User not authenticated")
	}

	message, err := h.chatConversationService.DeleteMessage(c.Context(), id, userID)
	if err != nil {
		return h.respondChatError(c, "Failed to delete message", err)
	}
	return response.Success(c, "Message deleted successfully", message)
}

func (h *ChatConversationHandler) respondChatError(c fiber.Ctx, message string, err error) error {
	switch {
	case errors.Is(err, apperrors.ErrChatConversationNotFound), errors.Is(err, apperrors.ErrChatMessageNotFound):
		return response.NotFound(c, message, err)
	case errors.Is(err, apperrors.ErrConversationNotOwned):
		return response.Forbidden(c, err.Error())
	default:
		return response.InternalServerError(c, message, err)
	}
}

// chatStreamWriteTimeout bounds each SSE frame write of an AI chat stream
// (see guildStreamWriteTimeout): fasthttp sets one absolute write deadline per
// response, so every frame pushes the connection's deadline this far ahead.
const chatStreamWriteTimeout = 10 * time.Second

// streamChatEvents writes the AI chat SSE stream: the initial event, every
// `ai_reasoning` / `ai_chunk`, then exactly one of `ai_complete` or `error`, and
// always a final `data: [DONE]`. See streamAIEvents.
func streamChatEvents(c fiber.Ctx, cancel context.CancelFunc, initialEvent map[string]any, chunks <-chan openrouter.Delta, complete <-chan dto.ChatMessageResponse, errCh <-chan error) error {
	return streamAIEvents(c, cancel, initialEvent, chunks, chatDeltaEvent, complete, errCh, "chat stream failed")
}

// chatDeltaEvent renders a model delta: reasoning and answer text are separate
// event types.
func chatDeltaEvent(delta openrouter.Delta) map[string]any {
	if delta.Reasoning != "" {
		return map[string]any{"type": "ai_reasoning", "data": delta.Reasoning}
	}
	return map[string]any{"type": "ai_chunk", "data": delta.Content}
}

// streamAIEvents writes an AI SSE stream (chat and article generation share
// the frame format): the optional initial event, chunkEvent of every chunk, then
// exactly one of `ai_complete` (data: the complete value) or `error`, and
// always a final `data: [DONE]`. cancel is the service ctx's CancelFunc; the
// writer calls it whenever it ends, so a client disconnect (a failed write or
// flush) aborts the OpenRouter request, lets the producer goroutines exit and
// skips saving a partial reply. The fiber ctx must not be used inside the
// writer.
func streamAIEvents[C, T any](c fiber.Ctx, cancel context.CancelFunc, initialEvent map[string]any, chunks <-chan C, chunkEvent func(C) map[string]any, complete <-chan T, errCh <-chan error, failureLog string) error {
	c.Set(fiber.HeaderContentType, "text/event-stream")
	c.Set(fiber.HeaderCacheControl, "no-cache")
	c.Set("Connection", "keep-alive")

	conn := c.RequestCtx().Conn()
	c.RequestCtx().SetBodyStreamWriter(func(w *bufio.Writer) {
		defer cancel()

		write := func(frame string) error {
			if conn != nil {
				if err := conn.SetWriteDeadline(time.Now().Add(chatStreamWriteTimeout)); err != nil {
					return err
				}
			}
			if _, err := w.WriteString(frame); err != nil {
				return err
			}
			return w.Flush()
		}

		if initialEvent != nil {
			if err := writeSSE(write, initialEvent); err != nil {
				return
			}
		}

		for chunk := range chunks {
			if err := writeSSE(write, chunkEvent(chunk)); err != nil {
				return
			}
		}

		if err, ok := <-errCh; ok && err != nil {
			chatLog.Error(failureLog, "error", err)
			if err := writeSSE(write, map[string]any{
				"type": "error",
				"data": streamErrorMessage(err),
			}); err != nil {
				return
			}
		} else if msg, ok := <-complete; ok {
			if err := writeSSE(write, map[string]any{
				"type": "ai_complete",
				"data": msg,
			}); err != nil {
				return
			}
		}

		_ = write("data: [DONE]\n\n")
	})
	return nil
}

func writeSSE(write func(string) error, payload any) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return write("data: " + string(data) + "\n\n")
}

// msgAIGenerationFailed is what clients see when the AI provider fails. The
// upstream detail (credit limits, key settings URLs, provider names) is only
// logged.
const msgAIGenerationFailed = "AI generation failed. Please try again later."

// streamErrorMessage is the `error` event text for err. Only our own errors
// are named; anything else gets the generic message. Callers log err.
func streamErrorMessage(err error) string {
	switch {
	case errors.Is(err, apperrors.ErrChatAIResponseSaveFailed):
		return "Failed to save AI response"
	case errors.Is(err, apperrors.ErrAIEmptyResponse):
		return apperrors.ErrAIEmptyResponse.Error()
	default:
		return msgAIGenerationFailed
	}
}
