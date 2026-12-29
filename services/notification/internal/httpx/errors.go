// Package httpx contains the JSON error contract for the notification service.
package httpx

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// ErrorResponse is the standard JSON body for service errors.
type ErrorResponse struct {
	Error string `json:"error"`
}

// AbortWithError stops the request chain and writes a JSON error response.
func AbortWithError(c *gin.Context, status int, message string) {
	c.AbortWithStatusJSON(status, ErrorResponse{Error: message})
}

// InternalError writes a generic 500 response without leaking internals.
func InternalError(c *gin.Context) {
	AbortWithError(c, http.StatusInternalServerError, "internal server error")
}
