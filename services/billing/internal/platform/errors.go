package platform

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

// ErrorResponse is the standard JSON body for service errors.
type ErrorResponse struct {
	Error string `json:"error"`
}

// SpringErrorResponse mirrors the Spring Boot default error body used by the
// Java core for framework-level 400/403 responses.
type SpringErrorResponse struct {
	Timestamp string `json:"timestamp"`
	Status    int    `json:"status"`
	Error     string `json:"error"`
	Path      string `json:"path"`
}

// AbortWithError stops the request chain and writes a JSON error response.
func AbortWithError(c *gin.Context, status int, message string) {
	c.AbortWithStatusJSON(status, ErrorResponse{Error: message})
}

// InternalError writes a generic 500 response without leaking internals.
func InternalError(c *gin.Context) {
	AbortWithError(c, http.StatusInternalServerError, "internal server error")
}

// AbortWithSpringError writes the Spring Boot default error shape. The core
// emits this shape for validation failures and for AccessDenied responses when
// a valid token has the wrong role.
func AbortWithSpringError(c *gin.Context, status int, message string) {
	c.AbortWithStatusJSON(status, SpringErrorResponse{
		Timestamp: FormatSpringTimestamp(time.Now()),
		Status:    status,
		Error:     message,
		Path:      c.Request.URL.Path,
	})
}

// Text writes a text/plain body with the exact content type used by Spring.
func Text(c *gin.Context, status int, body string) {
	c.Data(status, "text/plain;charset=UTF-8", []byte(body))
}
