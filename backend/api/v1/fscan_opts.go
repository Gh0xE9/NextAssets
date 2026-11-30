package v1

import (
	"net/http"

	"github.com/Gh0xE9/NextAssets/backend/biz/fscanopts"
	"github.com/gin-gonic/gin"
)

func RegisterFscanOpts(r gin.IRoutes) {
	r.GET("/fscan/opts", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"fields": fscanopts.Catalog()})
	})
}
