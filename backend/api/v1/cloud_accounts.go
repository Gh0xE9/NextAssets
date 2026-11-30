package v1

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/Gh0xE9/NextAssets/backend/biz/cloudaccount"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type accountReq struct {
	Provider        string `json:"provider"`
	Name            string `json:"name"`
	SecretID        string `json:"secret_id"`
	SecretKey       string `json:"secret_key"`
	ClearSecretID   bool   `json:"clear_secret_id"`
	ClearSecretKey  bool   `json:"clear_secret_key"`
	Region          string `json:"region"`
	Regions         string `json:"regions"`
	InstanceType    string `json:"instance_type"`
	ImageID         string `json:"image_id"`
	VPCID           string `json:"vpc_id"`
	SubnetID        string `json:"subnet_id"`
	SecurityGroupID string `json:"security_group_id"`
	Endpoint        string `json:"endpoint"`
	Remark          string `json:"remark"`
}

func (r accountReq) input() cloudaccount.Input {
	return cloudaccount.Input{
		Provider:        r.Provider,
		Name:            r.Name,
		SecretID:        r.SecretID,
		SecretKey:       r.SecretKey,
		ClearSecretID:   r.ClearSecretID,
		ClearSecretKey:  r.ClearSecretKey,
		Region:          r.Region,
		Regions:         r.Regions,
		InstanceType:    r.InstanceType,
		ImageID:         r.ImageID,
		VPCID:           r.VPCID,
		SubnetID:        r.SubnetID,
		SecurityGroupID: r.SecurityGroupID,
		Endpoint:        r.Endpoint,
		Remark:          r.Remark,
	}
}

func publicAccounts(rows []cloudaccount.Account) []cloudaccount.PublicAccount {
	out := make([]cloudaccount.PublicAccount, 0, len(rows))
	for _, a := range rows {
		out = append(out, a.Public())
	}
	return out
}

func (h *CloudHandler) ListAccounts(c *gin.Context) {
	provider := strings.TrimSpace(c.Query("provider"))
	rows, err := cloudaccount.List(h.db, provider)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to list cloud accounts"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": publicAccounts(rows), "total": len(rows)})
}

func (h *CloudHandler) CreateAccount(c *gin.Context) {
	var req accountReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters"})
		return
	}
	a, err := cloudaccount.Create(h.db, req.input())
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, a.Public())
}

func (h *CloudHandler) UpdateAccount(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters"})
		return
	}
	var req accountReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters"})
		return
	}
	a, err := cloudaccount.Update(h.db, uint(id), req.input())
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			c.JSON(http.StatusNotFound, gin.H{"error": "Cloud account not found"})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, a.Public())
}

func (h *CloudHandler) DeleteAccount(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters"})
		return
	}
	if err := cloudaccount.Delete(h.db, uint(id)); err != nil {
		if err == gorm.ErrRecordNotFound {
			c.JSON(http.StatusNotFound, gin.H{"error": "Cloud account not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to delete the cloud account"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Deleted"})
}
