package handler

import (
	domain "github.com/qtuanph-devops/qlnt-platform/services/notification/internal/domain"
	"github.com/qtuanph-devops/qlnt-platform/services/notification/internal/platform"
)

// NotificationResponse is the core-compatible inbox item. linkApi is the
// contract name; linkAPI is kept as an alias for the existing React clients
// that read notification.linkAPI.
type NotificationResponse struct {
	ID            int64   `json:"id"`
	ResidentID    int64   `json:"residentId"`
	Message       string  `json:"message"`
	LinkHeader    *string `json:"linkHeader"`
	LinkAPI       *string `json:"linkApi"`
	LinkAPICompat *string `json:"linkAPI"`
	Read          bool    `json:"read"`
	CreatedAt     string  `json:"createdAt"`
}

// CheckResponse is the exact body of GET /api/notifications/check.
type CheckResponse struct {
	UnreadNotifications []NotificationResponse `json:"unreadNotifications"`
	ReadNotifications   []NotificationResponse `json:"readNotifications"`
	UnreadCount         int                    `json:"unreadCount"`
}

// ManualNotificationResponse is one admin broadcast.
type ManualNotificationResponse struct {
	ID          int64   `json:"id"`
	Message     string  `json:"message"`
	ResidentIDs []int64 `json:"residentIds"`
	CreatedAt   string  `json:"createdAt"`
}

// BatchSendResponse is the result of POST /api/admin/notifications/batch/send.
type BatchSendResponse struct {
	Success      bool              `json:"success"`
	SuccessCount int               `json:"successCount"`
	FailedUsers  map[string]string `json:"failedUsers"`
	FailedCount  int               `json:"failedCount"`
	Message      string            `json:"message"`
}

func toNotificationResponse(item domain.Notification) NotificationResponse {
	return NotificationResponse{
		ID:            item.ID,
		ResidentID:    item.ResidentID,
		Message:       item.Message,
		LinkHeader:    item.LinkHeader,
		LinkAPI:       item.LinkAPI,
		LinkAPICompat: item.LinkAPI,
		Read:          item.IsRead,
		CreatedAt:     platform.FormatDateTime(item.CreatedAt),
	}
}

func toNotificationResponses(items []domain.Notification) []NotificationResponse {
	responses := make([]NotificationResponse, 0, len(items))
	for _, item := range items {
		responses = append(responses, toNotificationResponse(item))
	}
	return responses
}

func toCheckResponse(result domain.CheckResult) CheckResponse {
	return CheckResponse{
		UnreadNotifications: toNotificationResponses(result.Unread),
		ReadNotifications:   toNotificationResponses(result.Read),
		UnreadCount:         result.Count,
	}
}

func toManualNotificationResponses(items []domain.ManualNotification) []ManualNotificationResponse {
	responses := make([]ManualNotificationResponse, 0, len(items))
	for _, item := range items {
		residentIDs := item.ResidentIDs
		if residentIDs == nil {
			residentIDs = make([]int64, 0)
		}
		responses = append(responses, ManualNotificationResponse{
			ID:          item.ID,
			Message:     item.Message,
			ResidentIDs: residentIDs,
			CreatedAt:   platform.FormatDateTime(item.CreatedAt),
		})
	}
	return responses
}
