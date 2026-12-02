package handler

import (
	"context"
	"strconv"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

type SharedAccessHandler struct {
	service *service.SharedAccessService
}

func NewSharedAccessHandler(access *service.SharedAccessService) *SharedAccessHandler {
	return &SharedAccessHandler{service: access}
}

func (h *SharedAccessHandler) RequireAdminSession(c *gin.Context) {
	if c.GetString("auth_method") != "jwt" {
		c.Abort()
		response.Forbidden(c, "An administrator session is required")
		return
	}
	c.Next()
}

func (h *SharedAccessHandler) RequireUserSession(c *gin.Context) {
	if c.GetString("auth_method") == service.AuditAuthMethodMCPOAuth {
		c.Abort()
		response.Forbidden(c, "A user session is required")
		return
	}
	c.Header("Cache-Control", "no-store")
	c.Next()
}

func (h *SharedAccessHandler) GetGrants(c *gin.Context) {
	userID, ok := sharedAccessID(c, "id")
	if !ok {
		return
	}
	keys, groups, err := h.service.GetGrants(c.Request.Context(), userID)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, gin.H{"api_keys": keys, "groups": groups})
}

func (h *SharedAccessHandler) ReplaceGrants(c *gin.Context) {
	userID, ok := sharedAccessID(c, "id")
	if !ok {
		return
	}
	var request struct {
		APIKeyIDs []int64 `json:"api_key_ids" binding:"required,max=500,unique,dive,gt=0"`
		GroupIDs  []int64 `json:"group_ids" binding:"required,max=500,unique,dive,gt=0"`
	}
	if err := c.ShouldBindJSON(&request); err != nil {
		response.BadRequest(c, "Provide valid API key and group ID lists")
		return
	}
	if response.ErrorFrom(c, h.service.ReplaceGrants(c.Request.Context(), userID, request.APIKeyIDs, request.GroupIDs)) {
		return
	}
	response.Success(c, nil)
}

func (h *SharedAccessHandler) ListKeyChoices(c *gin.Context) {
	search := strings.TrimSpace(c.Query("search"))
	if len(search) > 250 {
		response.BadRequest(c, "Search is too long")
		return
	}
	params := sharedAccessPage(c)
	keys, total, err := h.service.ListKeyChoices(c.Request.Context(), search, params)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Paginated(c, keys, total, params.Page, params.PageSize)
}

func (h *SharedAccessHandler) GetSharedAccess(c *gin.Context) {
	userID, ok := sharedAccessUser(c)
	if !ok {
		return
	}
	keys, groups, err := h.service.GetSharedAccess(c.Request.Context(), userID)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, gin.H{"api_keys": keys, "groups": groups})
}

func (h *SharedAccessHandler) RevealKey(c *gin.Context) {
	userID, ok := sharedAccessUser(c)
	if !ok {
		return
	}
	keyID, ok := sharedAccessID(c, "key_id")
	if !ok {
		return
	}
	key, err := h.service.RevealKey(c.Request.Context(), userID, keyID)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, gin.H{"key": key})
}

func (h *SharedAccessHandler) ListAccounts(c *gin.Context) {
	userID, ok := sharedAccessUser(c)
	if !ok {
		return
	}
	groupID, ok := sharedAccessID(c, "group_id")
	if !ok {
		return
	}
	params := sharedAccessPage(c)
	accounts, total, err := h.service.ListAccounts(c.Request.Context(), userID, groupID, params)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Paginated(c, accounts, total, params.Page, params.PageSize)
}

func (h *SharedAccessHandler) GetLimits(c *gin.Context) {
	userID, groupID, accountID, ok := sharedAccountIDs(c)
	if !ok {
		return
	}
	limits, err := h.service.GetLimits(c.Request.Context(), userID, groupID, accountID)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, limits)
}

func (h *SharedAccessHandler) Reset(c *gin.Context) {
	userID, groupID, accountID, ok := sharedAccountIDs(c)
	if !ok {
		return
	}
	var request struct {
		Kind string `json:"kind" binding:"required,oneof=local upstream"`
	}
	if err := c.ShouldBindJSON(&request); err != nil {
		response.BadRequest(c, "Invalid quota reset type")
		return
	}
	key := c.GetHeader("Idempotency-Key")
	if key == "" {
		response.ErrorFrom(c, service.ErrIdempotencyKeyRequired)
		return
	}
	payload := gin.H{"group_id": groupID, "account_id": accountID, "kind": request.Kind}
	executeUserIdempotentJSON(c, "user.shared_access.reset", payload, service.DefaultWriteIdempotencyTTL(), func(ctx context.Context) (any, error) {
		return h.service.Reset(ctx, userID, groupID, accountID, request.Kind, key)
	})
}

func sharedAccessPage(c *gin.Context) pagination.PaginationParams {
	page, size := response.ParsePagination(c)
	return pagination.PaginationParams{Page: page, PageSize: min(size, 100)}
}

func sharedAccessID(c *gin.Context, param string) (int64, bool) {
	id, err := strconv.ParseInt(c.Param(param), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid resource ID")
		return 0, false
	}
	return id, true
}

func sharedAccessUser(c *gin.Context) (int64, bool) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated")
		return 0, false
	}
	return subject.UserID, true
}

func sharedAccountIDs(c *gin.Context) (userID, groupID, accountID int64, ok bool) {
	userID, ok = sharedAccessUser(c)
	if !ok {
		return
	}
	groupID, ok = sharedAccessID(c, "group_id")
	if !ok {
		return
	}
	accountID, ok = sharedAccessID(c, "account_id")
	return
}
