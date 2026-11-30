package v1

import (
	"bytes"
	"net/http"
	"net/url"
	"strconv"

	"github.com/Gh0xE9/NextAssets/backend/biz/report"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// ReportHandler 报告导出:?format=xlsx|pdf
type ReportHandler struct{ db *gorm.DB }

func NewReportHandler(db *gorm.DB) *ReportHandler { return &ReportHandler{db: db} }

func (h *ReportHandler) RegisterRoutes(api gin.IRoutes) {
	api.GET("/projects/:id/report", func(c *gin.Context) { h.export(c, true) })
	api.GET("/scan-tasks/:id/report", func(c *gin.Context) { h.export(c, false) })
}

func (h *ReportHandler) export(c *gin.Context, project bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效 ID"})
		return
	}
	format := c.DefaultQuery("format", "xlsx")
	if format != "xlsx" && format != "pdf" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "format 只能是 xlsx 或 pdf"})
		return
	}
	var r *report.Report
	if project {
		r, err = report.ProjectReport(h.db, uint(id))
	} else {
		r, err = report.TaskReport(h.db, uint(id))
	}
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	var buf bytes.Buffer
	ctype := "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	if format == "pdf" {
		ctype = "application/pdf"
		err = report.WritePDF(r, &buf)
	} else {
		err = report.WriteXLSX(r, &buf)
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "生成报告失败: " + err.Error()})
		return
	}
	name := r.FileBase + "." + format
	c.Header("Content-Disposition", "attachment; filename=\"report."+format+"\"; filename*=UTF-8''"+url.PathEscape(name))
	c.Header("Cache-Control", "no-store")
	c.Data(http.StatusOK, ctype, buf.Bytes())
}
