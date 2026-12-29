package handler

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	identity "github.com/qtuanph-devops/qlnt-platform/services/identity/internal/domain"
	"github.com/qtuanph-devops/qlnt-platform/services/identity/internal/httpx"
)

type editUserResponse struct {
	Resident residentDTO `json:"resident"`
}

type batchDeleteResponse struct {
	Success      bool    `json:"success"`
	DeletedCount int     `json:"deletedCount"`
	FailedIDs    []int64 `json:"failedIds"`
}

type batchActivateResponse struct {
	Success        bool    `json:"success"`
	ActivatedCount int     `json:"activatedCount"`
	FailedIDs      []int64 `json:"failedIds"`
}

// AddUser handles POST /api/admin/users/add.
func (h *AdminHandler) AddUser(c *gin.Context) {
	var request manualUserRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		httpx.AbortWithError(c, http.StatusBadRequest, "invalid request")
		return
	}

	if _, err := h.service.CreateUserAs(c.Request.Context(), currentSubject(c), request.input()); err != nil {
		if errs, ok := validationErrors(err); ok {
			c.JSON(http.StatusBadRequest, errs)
			return
		}
		if errors.Is(err, identity.ErrUsernameTaken) {
			writeFieldError(c, "name", "Name already exists")
			return
		}
		if errors.Is(err, identity.ErrEmailTaken) {
			writeFieldError(c, "email", "Email already exists")
			return
		}
		if errors.Is(err, identity.ErrForbidden) {
			httpx.AbortWithError(c, http.StatusForbidden, "forbidden")
			return
		}
		writeServerError(c, h.logger, "add user failed", err)
		return
	}
	c.String(http.StatusOK, "User added successfully")
}

// DeleteUser handles POST /api/admin/users/delete/{id}.
func (h *AdminHandler) DeleteUser(c *gin.Context) {
	id, ok := parseUserID(c)
	if !ok {
		c.String(http.StatusNotFound, "User not found")
		return
	}
	if err := h.service.DeleteOwnedUserAs(c.Request.Context(), currentSubject(c), id); err != nil {
		h.writeMutationError(c, err)
		return
	}
	c.String(http.StatusOK, "success")
}

// DeactivateUser handles POST /api/admin/users/deactivate/{id}.
func (h *AdminHandler) DeactivateUser(c *gin.Context) {
	h.setActivation(c, false)
}

// ActivateUser handles POST /api/admin/users/activate/{id}.
func (h *AdminHandler) ActivateUser(c *gin.Context) {
	h.setActivation(c, true)
}

// EditUser handles POST /api/admin/users/edit/{id}.
func (h *AdminHandler) EditUser(c *gin.Context) {
	id, ok := parseUserID(c)
	if !ok {
		c.String(http.StatusNotFound, "User not found")
		return
	}
	var request residentUpdateRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		httpx.AbortWithError(c, http.StatusBadRequest, "invalid request")
		return
	}

	if _, err := h.service.UpdateResidentAs(c.Request.Context(), currentSubject(c), id, request.input()); err != nil {
		if errs, ok := validationErrors(err); ok {
			writeValidationErrors(c, errs)
			return
		}
		h.writeMutationError(c, err)
		return
	}
	c.String(http.StatusOK, "updated")
}

// GetUserForEdit handles GET /api/admin/users/edit/{id}.
func (h *AdminHandler) GetUserForEdit(c *gin.Context) {
	id, ok := parseUserID(c)
	if !ok {
		c.String(http.StatusNotFound, "User not found")
		return
	}
	account, err := h.service.GetAccountByID(c.Request.Context(), id)
	if err != nil {
		if errors.Is(err, identity.ErrNotFound) {
			c.String(http.StatusNotFound, "User not found")
			return
		}
		writeServerError(c, h.logger, "load user for edit failed", err)
		return
	}
	if account.Resident == nil {
		c.String(http.StatusNotFound, "Resident not found")
		return
	}
	c.JSON(http.StatusOK, editUserResponse{Resident: toResidentDTO(account)})
}

// ResidentInfo handles GET /api/admin/users/resident-info/{userId}.
func (h *AdminHandler) ResidentInfo(c *gin.Context) {
	id, ok := parsePathID(c, "userId")
	if !ok {
		c.String(http.StatusNotFound, "Không tìm thấy cư dân")
		return
	}
	resident, err := h.service.ResidentForUser(c.Request.Context(), id)
	if err != nil {
		if errors.Is(err, identity.ErrNotFound) {
			c.String(http.StatusNotFound, "Không tìm thấy cư dân")
			return
		}
		writeServerError(c, h.logger, "load resident info failed", err)
		return
	}
	c.JSON(http.StatusOK, toResidentResponse(resident))
}

// BatchDelete handles POST /api/admin/users/batch/delete.
func (h *AdminHandler) BatchDelete(c *gin.Context) {
	ids, ok := bindBatchIDs(c)
	if !ok {
		writeBatchEmpty(c)
		return
	}
	result, err := h.service.BatchDeleteUsers(c.Request.Context(), currentSubject(c), ids)
	if err != nil {
		if errors.Is(err, identity.ErrForbidden) {
			httpx.AbortWithError(c, http.StatusForbidden, "forbidden")
			return
		}
		writeServerError(c, h.logger, "batch delete failed", err)
		return
	}
	c.JSON(http.StatusOK, batchDeleteResponse{
		Success:      result.Success,
		DeletedCount: result.DeletedCount,
		FailedIDs:    nonNilIDs(result.FailedIDs),
	})
}

// BatchActivate handles POST /api/admin/users/batch/activate.
func (h *AdminHandler) BatchActivate(c *gin.Context) {
	ids, ok := bindBatchIDs(c)
	if !ok {
		writeBatchEmpty(c)
		return
	}
	result, err := h.service.BatchActivateUsers(c.Request.Context(), currentSubject(c), ids)
	if err != nil {
		if errors.Is(err, identity.ErrForbidden) {
			httpx.AbortWithError(c, http.StatusForbidden, "forbidden")
			return
		}
		writeServerError(c, h.logger, "batch activate failed", err)
		return
	}
	c.JSON(http.StatusOK, batchActivateResponse{
		Success:        result.Success,
		ActivatedCount: result.ActivatedCount,
		FailedIDs:      nonNilIDs(result.FailedIDs),
	})
}

func (h *AdminHandler) setActivation(c *gin.Context, active bool) {
	id, ok := parseUserID(c)
	if !ok {
		c.String(http.StatusNotFound, "User not found")
		return
	}
	if err := h.service.SetActivationAs(c.Request.Context(), currentSubject(c), id, active); err != nil {
		h.writeMutationError(c, err)
		return
	}
	c.String(http.StatusOK, "success")
}

func (h *AdminHandler) writeMutationError(c *gin.Context, err error) {
	if errors.Is(err, identity.ErrNotFound) {
		c.String(http.StatusNotFound, "User not found")
		return
	}
	if errors.Is(err, identity.ErrForbidden) {
		httpx.AbortWithError(c, http.StatusForbidden, "forbidden")
		return
	}
	h.logger.Error("admin user mutation failed",
		"path", c.FullPath(),
		"error", err,
	)
	c.String(http.StatusInternalServerError, "error")
}

func parseUserID(c *gin.Context) (int64, bool) {
	return parsePathID(c, "id")
}

func parsePathID(c *gin.Context, name string) (int64, bool) {
	value, err := strconv.ParseInt(c.Param(name), 10, 64)
	if err != nil || value <= 0 {
		return 0, false
	}
	return value, true
}

func bindBatchIDs(c *gin.Context) ([]int64, bool) {
	var request batchRequest
	if err := c.ShouldBindJSON(&request); err != nil || len(request.IDs) == 0 {
		return nil, false
	}
	return request.IDs, true
}

func writeBatchEmpty(c *gin.Context) {
	c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "No users selected"})
}

func nonNilIDs(ids []int64) []int64 {
	if ids == nil {
		return make([]int64, 0)
	}
	return ids
}
