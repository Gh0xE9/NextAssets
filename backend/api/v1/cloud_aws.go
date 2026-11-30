package v1

import (
	"context"
	"net/http"
	"time"

	"github.com/Gh0xE9/NextAssets/backend/biz/cloudaws"
	"github.com/Gh0xE9/NextAssets/backend/biz/node"

	"github.com/gin-gonic/gin"
)

// awsClientFactory is replaceable in tests.
var awsClientFactory = cloudaws.NewClientFactory

func (h *CloudHandler) registerAWSRoutes(r gin.IRoutes) {
	r.POST("/aws/test", h.AWSTest)
	r.POST("/aws/sync", h.AWSSync)
}

// AWSTest verifies the stored credentials with ec2:DescribeRegions.
func (h *CloudHandler) AWSTest(c *gin.Context) {
	cfg, err := cloudaws.ConfigFromSettings(h.db)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 30*time.Second)
	defer cancel()
	regions, err := cloudaws.ListRegions(ctx, awsClientFactory(cfg)(cfg.Regions[0]))
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"success": false, "message": "AWS connection failed: " + err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "AWS connection OK", "regions": regions})
}

type awsSyncReq struct {
	ProjectID *uint  `json:"project_id"`
	Regions   string `json:"regions"`
}

// AWSSync imports EC2 instances and Elastic IPs from the configured regions
// into assets.
func (h *CloudHandler) AWSSync(c *gin.Context) {
	var req awsSyncReq
	_ = c.ShouldBindJSON(&req)
	cfg, err := cloudaws.ConfigFromSettings(h.db)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	regions := cfg.Regions
	if req.Regions != "" {
		rs, err := cloudaws.ParseRegions(req.Regions)
		if err != nil || len(rs) == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid AWS regions"})
			return
		}
		regions = rs
	}
	if req.ProjectID != nil {
		var n int64
		h.db.Model(&node.Project{}).Where("id = ?", *req.ProjectID).Count(&n)
		if n == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Project not found"})
			return
		}
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Minute)
	defer cancel()
	includePrivate := node.GetSetting(h.db, cloudaws.KeyIncludePrivate) == "true"
	res, err := cloudaws.Sync(ctx, h.db, awsClientFactory(cfg), regions, includePrivate, req.ProjectID)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error(), "result": res})
		return
	}
	c.JSON(http.StatusOK, res)
}
