package handler

import (
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	bffexport "github.com/qtuanph-devops/qlnt-platform/services/bff/internal/export"
)

const xlsxContentType = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"

// ExportUsers handles GET /api/export/users.
func (h *AdminHandler) ExportUsers(c *gin.Context) {
	rows, err := h.service.ExportUsers(c.Request.Context())
	if err != nil {
		writeError(c, h.logger, err)
		return
	}
	data, err := bffexport.UsersXLSX(rows)
	if err != nil {
		writeError(c, h.logger, err)
		return
	}

	filename := fmt.Sprintf("users_%s.xlsx", time.Now().UTC().Format("20060102_150405"))
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
	c.Data(http.StatusOK, xlsxContentType, data)
}
