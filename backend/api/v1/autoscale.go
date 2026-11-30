package v1

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/Gh0xE9/NextAssets/backend/biz/autoscale"
	"github.com/Gh0xE9/NextAssets/backend/biz/cloudaccount"
	"github.com/Gh0xE9/NextAssets/backend/biz/cloudnode"
	"github.com/Gh0xE9/NextAssets/backend/biz/node"
	data "github.com/Gh0xE9/NextAssets/backend/db"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// AutoscaleHandler serves the auto-scaling policy API under /api/v1/autoscale.
type AutoscaleHandler struct {
	db   *gorm.DB
	ctl  *autoscale.Controller
	fake bool
}

// CloudUserData builds node cloud-init from the platform settings, with the
// same checks as POST /cloud/provision.
func CloudUserData(db *gorm.DB) (cloudnode.UserDataFunc, error) {
	publicNATS := node.GetSetting(db, "platform.public_nats_url")
	if publicNATS == "" {
		return nil, fmt.Errorf("platform.public_nats_url is not set (scanner agents need a reachable NATS address); fill it in under System Settings")
	}
	if !ValidateNATSURL(publicNATS) {
		return nil, fmt.Errorf("Invalid platform.public_nats_url")
	}
	scannerImage := node.GetSetting(db, "scanner.image")
	if !ValidateImageRef(scannerImage) {
		return nil, fmt.Errorf("Invalid scanner image")
	}
	imageURL := node.GetSetting(db, "scanner.image_url")
	if imageURL != "" && !ValidateImageURL(imageURL) {
		return nil, fmt.Errorf("Invalid scanner.image_url")
	}
	return func(nodeID, token string) (string, error) {
		return cloudnode.BuildUserData(publicNATS, nodeID, token, scannerImage, imageURL), nil
	}, nil
}

// NewAutoscaleHandler wires the controller. NEXTASSETS_AUTOSCALE_FAKE=1 swaps
// the cloud for an in-memory fake so the feature can be tried locally without
// creating real instances.
func NewAutoscaleHandler(db *gorm.DB) *AutoscaleHandler {
	fake := autoscale.TestModeEnabled()
	factory := cloudnode.DefaultDriverFactory()
	if fake {
		factory = autoscale.SharedFakeCloud().Factory()
	}
	ctl := &autoscale.Controller{
		DB:       db,
		Provider: autoscale.DispatchProvider{DB: db, NewDriver: factory, UserData: CloudUserData},
		Redis:    data.RedisClient(),
	}
	if sec, err := strconv.Atoi(os.Getenv("NEXTASSETS_AUTOSCALE_INTERVAL_SEC")); err == nil && sec >= 5 {
		ctl.Interval = time.Duration(sec) * time.Second
	}
	return &AutoscaleHandler{db: db, ctl: ctl, fake: fake}
}

// Start launches the background controller.
func (h *AutoscaleHandler) Start() { h.ctl.Start() }

func (h *AutoscaleHandler) RegisterRoutes(r gin.IRoutes) {
	r.GET("/policy", h.GetPolicy)
	r.PUT("/policy", h.PutPolicy)
	r.GET("/status", h.Status)
	r.GET("/events", h.Events)
	r.POST("/dry-run", h.DryRun)
}

type policyReq struct {
	Enabled            bool   `json:"enabled"`
	AccountID          uint   `json:"account_id"`
	Region             string `json:"region"`
	HostRule           string `json:"host_rule"`
	MinNodes           int    `json:"min_nodes"`
	MaxNodes           int    `json:"max_nodes"`
	MaxInstances       int    `json:"max_instances"`
	ScaleUpCooldownMin int    `json:"scale_up_cooldown_min"`
	ScaleDownEnabled   bool   `json:"scale_down_enabled"`
	IdleTimeoutMin     int    `json:"idle_timeout_min"`
	ScheduleStart      string `json:"schedule_start"`
	ScheduleEnd        string `json:"schedule_end"`
}

func (h *AutoscaleHandler) GetPolicy(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"policy": autoscale.Load(h.db), "test_mode": h.fake})
}

// ValidatePolicy checks a policy request; it is exported for tests.
func ValidatePolicy(db *gorm.DB, req *policyReq) error {
	req.Region = strings.TrimSpace(req.Region)
	req.HostRule = strings.TrimSpace(req.HostRule)
	req.ScheduleStart = strings.TrimSpace(req.ScheduleStart)
	req.ScheduleEnd = strings.TrimSpace(req.ScheduleEnd)
	switch {
	case req.MinNodes < 0 || req.MinNodes > 20:
		return fmt.Errorf("min nodes must be between 0 and 20")
	case req.MaxNodes < 1 || req.MaxNodes > 20:
		return fmt.Errorf("max nodes must be between 1 and 20")
	case req.MaxInstances < 1 || req.MaxInstances > 20:
		return fmt.Errorf("the instance cap must be between 1 and 20")
	case req.MinNodes > req.MaxNodes:
		return fmt.Errorf("min nodes cannot be greater than max nodes")
	case req.MaxNodes > req.MaxInstances:
		return fmt.Errorf("max nodes cannot be greater than the instance cap")
	case req.ScaleUpCooldownMin < 1 || req.ScaleUpCooldownMin > 1440:
		return fmt.Errorf("the scale-up cooldown must be between 1 and 1440 minutes")
	case req.IdleTimeoutMin < 5 || req.IdleTimeoutMin > 1440:
		return fmt.Errorf("the idle timeout must be between 5 and 1440 minutes")
	case len(req.Region) > 64 || (req.Region != "" && !cloudIDRe.MatchString(req.Region)):
		return fmt.Errorf("invalid region")
	}
	if (req.ScheduleStart == "") != (req.ScheduleEnd == "") {
		return fmt.Errorf("set both the start and the end of the schedule window, or neither")
	}
	if req.ScheduleStart != "" {
		if _, ok := autoscale.ParseClock(req.ScheduleStart); !ok {
			return fmt.Errorf("invalid schedule time; use HH:MM")
		}
		if _, ok := autoscale.ParseClock(req.ScheduleEnd); !ok {
			return fmt.Errorf("invalid schedule time; use HH:MM")
		}
	}
	if req.HostRule != "" {
		cpu, gib, ok := cloudnode.ParseHostRule(req.HostRule)
		if !ok {
			return fmt.Errorf("invalid host rule; use a form such as 2C2G or 2g2c")
		}
		req.HostRule = cloudnode.FormatHostRule(cpu, gib)
	}
	if req.AccountID != 0 {
		a, err := cloudaccount.Get(db, req.AccountID)
		if err != nil {
			return fmt.Errorf("cloud account was not found")
		}
		if req.Enabled && !a.Ready() {
			return fmt.Errorf("credentials are missing on this account")
		}
	}
	if req.Enabled {
		if req.AccountID == 0 {
			return fmt.Errorf("select the cloud account used to create nodes")
		}
		if req.HostRule == "" {
			return fmt.Errorf("Select a host rule such as 2C2G")
		}
		if _, err := CloudUserData(db); err != nil {
			return err
		}
	}
	return nil
}

func (h *AutoscaleHandler) PutPolicy(c *gin.Context) {
	var req policyReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters"})
		return
	}
	if err := ValidatePolicy(h.db, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	before := autoscale.Load(h.db)
	p := before
	p.ID = 1
	p.Enabled = req.Enabled
	p.AccountID = req.AccountID
	p.Region = req.Region
	p.HostRule = req.HostRule
	p.MinNodes = req.MinNodes
	p.MaxNodes = req.MaxNodes
	p.MaxInstances = req.MaxInstances
	p.ScaleUpCooldownMin = req.ScaleUpCooldownMin
	p.ScaleDownEnabled = req.ScaleDownEnabled
	p.IdleTimeoutMin = req.IdleTimeoutMin
	p.ScheduleStart = req.ScheduleStart
	p.ScheduleEnd = req.ScheduleEnd
	// Saving is how the user says "try again" after fixing billing or keys.
	p.FailCount = 0
	p.NextAttemptAt = nil
	if err := h.db.Save(&p).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to save the auto-scaling policy"})
		return
	}
	h.ctl.RecordPolicyChange(before, p)
	c.JSON(http.StatusOK, gin.H{"message": "Auto-scaling policy saved", "policy": autoscale.Load(h.db)})
}

type managedNodeView struct {
	autoscale.ManagedNode
	Name   string `json:"name"`
	Status string `json:"status"`
}

func (h *AutoscaleHandler) Status(c *gin.Context) {
	res := h.ctl.Status(c.Request.Context())
	var managed []autoscale.ManagedNode
	h.db.Where("state = ?", "active").Order("created_at DESC").Find(&managed)
	views := make([]managedNodeView, 0, len(managed))
	for _, m := range managed {
		var n node.ScannerNode
		v := managedNodeView{ManagedNode: m}
		if h.db.Select("id", "name", "status").First(&n, m.NodeID).Error == nil {
			v.Name, v.Status = n.Name, n.Status
		}
		views = append(views, v)
	}
	c.JSON(http.StatusOK, gin.H{"policy": res.Policy, "plan": res.Plan, "managed": views, "test_mode": h.fake, "list_error": res.ListError})
}

func (h *AutoscaleHandler) Events(c *gin.Context) {
	var events []autoscale.Event
	h.db.Order("id DESC").Limit(100).Find(&events)
	c.JSON(http.StatusOK, gin.H{"items": events, "total": len(events)})
}

func (h *AutoscaleHandler) DryRun(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 30*time.Second)
	defer cancel()
	res, err := h.ctl.Tick(ctx, true)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, res)
}
