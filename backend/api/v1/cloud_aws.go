package v1

import (
	"context"
	"net/http"
	"time"

	"github.com/Gh0xE9/NextAssets/backend/biz/cloudaccount"
	"github.com/Gh0xE9/NextAssets/backend/biz/cloudaws"
	"github.com/Gh0xE9/NextAssets/backend/biz/cloudnode"
	"github.com/Gh0xE9/NextAssets/backend/biz/node"

	"github.com/gin-gonic/gin"
)

var awsClientFactory = cloudaws.NewClientFactory

var errSelectAWSAccount = errAWSAccountRequired{}

type errAWSAccountRequired struct{}

func (errAWSAccountRequired) Error() string {
	return "Select which AWS account to use"
}

func (h *CloudHandler) registerAWSRoutes(r gin.IRoutes) {
	r.POST("/aws/test", h.AWSTest)
	r.POST("/aws/sync", h.AWSSync)
}

type awsAccountReq struct {
	AccountID uint   `json:"account_id"`
	ProjectID *uint  `json:"project_id"`
	Regions   string `json:"regions"`
}

func (h *CloudHandler) resolveAWSConfig(accountID uint) (cloudaws.Config, string, error) {
	fallback := node.GetSetting(h.db, "aws.endpoint")
	if accountID != 0 {
		a, err := cloudaccount.Get(h.db, accountID)
		if err != nil {
			return cloudaws.Config{}, "", err
		}
		cfg, err := cloudnode.AWSConfigFromAccount(a, fallback)
		if err != nil {
			return cfg, a.Name, err
		}
		return cfg, a.Name, nil
	}
	rows, err := cloudaccount.List(h.db, cloudaccount.ProviderAWS)
	if err != nil {
		return cloudaws.Config{}, "", err
	}
	var ready []cloudaccount.Account
	for _, a := range rows {
		if a.Ready() {
			ready = append(ready, a)
		}
	}
	if len(ready) == 1 {
		cfg, err := cloudnode.AWSConfigFromAccount(ready[0], fallback)
		return cfg, ready[0].Name, err
	}
	if len(ready) > 1 {
		return cloudaws.Config{}, "", errSelectAWSAccount
	}
	cfg, err := cloudaws.ConfigFromSettings(h.db)
	return cfg, "", err
}

func (h *CloudHandler) AWSTest(c *gin.Context) {
	var req awsAccountReq
	_ = c.ShouldBindJSON(&req)
	cfg, name, err := h.resolveAWSConfig(req.AccountID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 30*time.Second)
	defer cancel()
	regions, err := cloudaws.ListRegions(ctx, awsClientFactory(cfg)(cfg.Regions[0]))
	if err != nil {
		msg := "AWS connection failed: " + err.Error()
		if name != "" {
			msg = "AWS account " + name + ": " + msg
		}
		c.JSON(http.StatusOK, gin.H{"success": false, "message": msg})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "AWS connection OK", "regions": regions, "account": name})
}

type awsSyncReq struct {
	AccountID uint   `json:"account_id"`
	ProjectID *uint  `json:"project_id"`
	Regions   string `json:"regions"`
}

func (h *CloudHandler) AWSSync(c *gin.Context) {
	var req awsSyncReq
	_ = c.ShouldBindJSON(&req)
	cfg, name, err := h.resolveAWSConfig(req.AccountID)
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
		msg := err.Error()
		if name != "" {
			msg = "AWS account " + name + ": " + msg
		}
		c.JSON(http.StatusBadGateway, gin.H{"error": msg, "result": res, "account": name})
		return
	}
	c.JSON(http.StatusOK, res)
}
