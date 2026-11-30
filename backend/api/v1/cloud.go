package v1

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/Gh0xE9/NextAssets/backend/biz/autoscale"
	"github.com/Gh0xE9/NextAssets/backend/biz/cloudaccount"
	"github.com/Gh0xE9/NextAssets/backend/biz/cloudnode"
	"github.com/Gh0xE9/NextAssets/backend/biz/node"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type CloudHandler struct {
	db        *gorm.DB
	newDriver cloudnode.DriverFactory
}

func NewCloudHandler(db *gorm.DB) *CloudHandler {
	if autoscale.TestModeEnabled() {
		return &CloudHandler{db: db, newDriver: autoscale.SharedFakeCloud().Factory()}
	}
	return &CloudHandler{db: db, newDriver: cloudnode.DefaultDriverFactory()}
}

func (h *CloudHandler) RegisterRoutes(r gin.IRoutes) {
	r.POST("/provision", h.Provision)
	r.POST("/terminate", h.Terminate)
	r.GET("/instances", h.Instances)
	r.GET("/host-rules", h.HostRules)
	r.GET("/accounts", h.ListAccounts)
	r.POST("/accounts", h.CreateAccount)
	r.PUT("/accounts/:id", h.UpdateAccount)
	r.DELETE("/accounts/:id", h.DeleteAccount)
	h.registerAWSRoutes(r)
}

type provisionReq struct {
	AccountIDs   []uint `json:"account_ids"`
	HostRule     string `json:"host_rule"`
	Region       string `json:"region"`
	InstanceType string `json:"instance_type"`
	Count        int64  `json:"count" binding:"required,min=1,max=20"`
	ScannerImage string `json:"scanner_image"`
}

func (h *CloudHandler) Provision(c *gin.Context) {
	var req provisionReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters"})
		return
	}
	if req.Count < 1 || req.Count > 20 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "The instance count must be between 1 and 20"})
		return
	}
	accounts, err := h.resolveAccounts(req.AccountIDs)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if len(accounts) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Select at least one Tencent Cloud or AWS account to dispatch nodes"})
		return
	}
	publicNATS := node.GetSetting(h.db, "platform.public_nats_url")
	if publicNATS == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "platform.public_nats_url is not set (scanner agents need a reachable NATS address); fill it in under System Settings"})
		return
	}
	scannerImage := req.ScannerImage
	if scannerImage == "" {
		scannerImage = node.GetSetting(h.db, "scanner.image")
	}
	if !ValidateImageRef(scannerImage) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid scanner image"})
		return
	}
	imageURL := node.GetSetting(h.db, "scanner.image_url")
	if imageURL != "" && !ValidateImageURL(imageURL) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid scanner.image_url"})
		return
	}
	if !ValidateNATSURL(publicNATS) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid platform.public_nats_url"})
		return
	}

	if strings.TrimSpace(req.HostRule) == "" && strings.TrimSpace(req.InstanceType) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Select a host rule such as 2C2G"})
		return
	}
	results := cloudnode.Dispatch(c.Request.Context(), h.db, accounts, cloudnode.Options{
		Region:       req.Region,
		InstanceType: req.InstanceType,
		HostRule:     req.HostRule,
		Count:        int(req.Count),
		NewDriver:    h.newDriver,
		UserData: func(nodeID, token string) (string, error) {
			return cloudnode.BuildUserData(publicNATS, nodeID, token, scannerImage, imageURL), nil
		},
	})
	c.JSON(http.StatusOK, gin.H{"message": "Provisioning request submitted", "nodes": results})
}

type terminateItem struct {
	AccountID  uint   `json:"account_id"`
	InstanceID string `json:"instance_id"`
	Region     string `json:"region"`
}

type terminateReq struct {
	Items       []terminateItem `json:"items"`
	AccountID   uint            `json:"account_id"`
	Region      string          `json:"region"`
	InstanceIDs []string        `json:"instance_ids"`
}

func (h *CloudHandler) Terminate(c *gin.Context) {
	var req terminateReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters: items or instance_ids is required"})
		return
	}
	items := make([]cloudnode.Instance, 0, len(req.Items)+len(req.InstanceIDs))
	for _, it := range req.Items {
		if strings.TrimSpace(it.InstanceID) == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Each item needs an instance_id"})
			return
		}
		items = append(items, cloudnode.Instance{AccountID: it.AccountID, InstanceID: it.InstanceID, Region: it.Region})
	}
	for _, id := range req.InstanceIDs {
		if strings.TrimSpace(id) == "" {
			continue
		}
		items = append(items, cloudnode.Instance{AccountID: req.AccountID, InstanceID: id, Region: req.Region})
	}
	if len(items) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters: items or instance_ids is required"})
		return
	}
	ids := uniqueAccountIDs(items, req.AccountID)
	accounts, err := h.loadAccountMap(ids)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if len(accounts) == 1 {
		var only uint
		for id := range accounts {
			only = id
		}
		for i := range items {
			if items[i].AccountID == 0 {
				items[i].AccountID = only
			}
		}
	}
	errs := cloudnode.Terminate(c.Request.Context(), accounts, items, cloudnode.Options{Region: req.Region, NewDriver: h.newDriver})
	if len(errs) == len(groupAccountIDs(items)) && len(errs) > 0 {
		c.JSON(http.StatusInternalServerError, gin.H{"error": errs[0].Error, "errors": errs})
		return
	}
	failed := map[uint]bool{}
	for _, e := range errs {
		failed[e.AccountID] = true
	}
	var archived []string
	for _, it := range items {
		if it.InstanceID == "" || failed[it.AccountID] {
			continue
		}
		archived = append(archived, it.InstanceID)
	}
	node.ArchiveByInstanceIDs(h.db, archived)
	c.JSON(http.StatusOK, gin.H{"message": "Termination request submitted", "errors": errs})
}

func (h *CloudHandler) Instances(c *gin.Context) {
	ids, err := parseIDList(c.Query("account_ids"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid account_ids"})
		return
	}
	if v := c.Query("account_id"); v != "" {
		id, err := strconv.ParseUint(v, 10, 64)
		if err != nil || id == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid account_id"})
			return
		}
		ids = append(ids, uint(id))
	}
	var accounts []cloudaccount.Account
	if len(ids) == 0 {
		accounts, err = cloudaccount.List(h.db, "")
	} else {
		accounts, err = cloudaccount.GetMany(h.db, ids)
	}
	if err != nil {
		if err == gorm.ErrRecordNotFound || strings.Contains(err.Error(), "was not found") {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to load cloud accounts"})
		return
	}
	configured := false
	for _, a := range accounts {
		if a.Ready() {
			configured = true
			break
		}
	}
	if !configured {
		c.JSON(http.StatusOK, gin.H{
			"total":      0,
			"items":      []any{},
			"errors":     []any{},
			"configured": false,
			"message":    "No Tencent Cloud or AWS accounts are configured; add them under System Settings",
		})
		return
	}
	items, errs := cloudnode.ListInstances(c.Request.Context(), accounts, cloudnode.Options{NewDriver: h.newDriver})
	failed := map[uint]bool{}
	for _, e := range errs {
		failed[e.AccountID] = true
	}
	live := map[uint][]string{}
	for _, it := range items {
		if it.InstanceID == "" || node.InstanceStateGone(it.InstanceState) {
			continue
		}
		live[it.AccountID] = append(live[it.AccountID], it.InstanceID)
	}
	for _, a := range accounts {
		if !a.Ready() || failed[a.ID] {
			continue
		}
		node.ReconcileAccountInstances(h.db, a.ID, live[a.ID])
	}
	c.JSON(http.StatusOK, gin.H{"total": len(items), "items": items, "errors": errs, "configured": true})
}

func (h *CloudHandler) HostRules(c *gin.Context) {
	ids, err := parseIDList(c.Query("account_ids"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid account_ids"})
		return
	}
	if v := c.Query("account_id"); v != "" {
		id, err := strconv.ParseUint(v, 10, 64)
		if err != nil || id == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid account_id"})
			return
		}
		ids = append(ids, uint(id))
	}
	var accounts []cloudaccount.Account
	if len(ids) == 0 {
		accounts, err = cloudaccount.List(h.db, "")
	} else {
		accounts, err = cloudaccount.GetMany(h.db, ids)
	}
	if err != nil {
		if err == gorm.ErrRecordNotFound || strings.Contains(err.Error(), "was not found") {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to load cloud accounts"})
		return
	}
	items, errs := cloudnode.ListHostRules(c.Request.Context(), accounts, cloudnode.Options{NewDriver: h.newDriver})
	c.JSON(http.StatusOK, gin.H{"total": len(items), "items": items, "errors": errs})
}

func (h *CloudHandler) resolveAccounts(ids []uint) ([]cloudaccount.Account, error) {
	if len(ids) == 0 {
		all, err := cloudaccount.List(h.db, "")
		if err != nil {
			return nil, err
		}
		var ready []cloudaccount.Account
		for _, a := range all {
			if a.Ready() {
				ready = append(ready, a)
			}
		}
		if len(ready) == 1 {
			return ready, nil
		}
		if len(ready) == 0 {
			return nil, fmt.Errorf("Select at least one Tencent Cloud or AWS account to dispatch nodes")
		}
		return nil, fmt.Errorf("Select which cloud account(s) to use to dispatch nodes")
	}
	if len(ids) > 20 {
		return nil, fmt.Errorf("Select at most 20 cloud accounts at a time")
	}
	return cloudaccount.GetMany(h.db, ids)
}

func (h *CloudHandler) loadAccountMap(ids []uint) (map[uint]cloudaccount.Account, error) {
	needed := make([]uint, 0, len(ids))
	for _, id := range ids {
		if id != 0 {
			needed = append(needed, id)
		}
	}
	out := map[uint]cloudaccount.Account{}
	if len(needed) == 0 {
		all, err := cloudaccount.List(h.db, "")
		if err != nil {
			return nil, err
		}
		var ready []cloudaccount.Account
		for _, a := range all {
			if a.Ready() {
				ready = append(ready, a)
			}
		}
		if len(ready) == 1 {
			out[ready[0].ID] = ready[0]
			return out, nil
		}
		return nil, fmt.Errorf("Select which cloud account the instances belong to")
	}
	rows, err := cloudaccount.GetMany(h.db, needed)
	if err != nil {
		return nil, err
	}
	for _, a := range rows {
		out[a.ID] = a
	}
	return out, nil
}

func uniqueAccountIDs(items []cloudnode.Instance, extra uint) []uint {
	seen := map[uint]bool{}
	var ids []uint
	if extra != 0 {
		seen[extra] = true
		ids = append(ids, extra)
	}
	for _, it := range items {
		if it.AccountID == 0 || seen[it.AccountID] {
			continue
		}
		seen[it.AccountID] = true
		ids = append(ids, it.AccountID)
	}
	return ids
}

func groupAccountIDs(items []cloudnode.Instance) []uint {
	return uniqueAccountIDs(items, 0)
}

func parseIDList(v string) ([]uint, error) {
	if strings.TrimSpace(v) == "" {
		return nil, nil
	}
	var ids []uint
	for _, p := range strings.Split(v, ",") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		n, err := strconv.ParseUint(p, 10, 64)
		if err != nil || n == 0 {
			return nil, fmt.Errorf("invalid id")
		}
		ids = append(ids, uint(n))
	}
	return ids, nil
}
