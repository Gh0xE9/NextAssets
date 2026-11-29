package v1

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/http"
	"time"

	"github.com/Gh0xE9/NextAssets/backend/biz/node"

	"github.com/gin-gonic/gin"
	"github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common"
	"github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common/profile"
	cvm "github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/cvm/v20170312"
	"gorm.io/gorm"
)

type CloudHandler struct {
	db *gorm.DB
}

func NewCloudHandler(db *gorm.DB) *CloudHandler {
	return &CloudHandler{db}
}

func (h *CloudHandler) RegisterRoutes(r gin.IRoutes) {
	r.POST("/provision", h.Provision)
	r.POST("/terminate", h.Terminate)
	r.GET("/instances", h.Instances)
}

func (h *CloudHandler) cloudCreds() (secretID, secretKey string, ok bool) {
	secretID = node.GetSetting(h.db, "cloud.secret_id")
	secretKey = node.GetSetting(h.db, "cloud.secret_key")
	return secretID, secretKey, secretID != "" && secretKey != ""
}

func (h *CloudHandler) newCvmClient(region string) (*cvm.Client, error) {
	id, key, ok := h.cloudCreds()
	if !ok {
		return nil, fmt.Errorf("缺少腾讯云凭证，请在「系统设置」中配置 cloud.secret_id / cloud.secret_key")
	}

	// region 为空时的兜底在 handler 层处理
	credential := common.NewCredential(id, key)
	cpf := profile.NewClientProfile()
	return cvm.NewClient(credential, region, cpf)
}

type provisionReq struct {
	Region       string `json:"region"`
	InstanceType string `json:"instance_type" binding:"required"`
	Count        int64  `json:"count" binding:"required,min=1,max=20"`
	ScannerImage string `json:"scanner_image"`
}

// Provision 批量开通扫描节点云主机：先为每台创建 ScannerNode（token 一次下发），再调 RunInstances
func (h *CloudHandler) Provision(c *gin.Context) {
	var req provisionReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}
	if _, _, ok := h.cloudCreds(); !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "缺少腾讯云凭证，请在「系统设置」中配置 cloud.secret_id / cloud.secret_key"})
		return
	}
	region := req.Region
	if region == "" {
		region = node.GetSetting(h.db, "cloud.region")
	}
	publicNATS := node.GetSetting(h.db, "platform.public_nats_url")
	if publicNATS == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "缺少 platform.public_nats_url 配置（scanner agent 需要可访问的 NATS 地址），请在「系统设置」中填写"})
		return
	}
	imageID := node.GetSetting(h.db, "cloud.image_id")
	scannerImage := req.ScannerImage
	if scannerImage == "" {
		scannerImage = node.GetSetting(h.db, "scanner.image")
	}

	client, err := h.newCvmClient(region)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	type provisioned struct {
		NodeID     uint   `json:"node_id"`
		Token      string `json:"token"`
		InstanceID string `json:"instance_id,omitempty"`
	}
	results := make([]provisioned, 0, req.Count)

	for i := int64(0); i < req.Count; i++ {
		tokenBytes := make([]byte, 16)
		_, _ = rand.Read(tokenBytes)
		token := hex.EncodeToString(tokenBytes)
		n := node.ScannerNode{Name: fmt.Sprintf("cloud-%s-%d", region, time.Now().Unix()), Region: region, Token: token, Status: "unknown"}
		if err := h.db.Create(&n).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "创建节点记录失败: " + err.Error()})
			return
		}

		userData := buildCloudInit(publicNATS, fmt.Sprintf("%d", n.ID), token, scannerImage)
		runReq := cvm.NewRunInstancesRequest()
		runReq.ImageId = common.StringPtr(imageID)
		runReq.InstanceType = common.StringPtr(req.InstanceType)
		runReq.InstanceCount = common.Int64Ptr(1)
		runReq.InstanceName = common.StringPtr("nextassets-scanner")
		runReq.UserData = common.StringPtr(base64.StdEncoding.EncodeToString([]byte(userData)))
		if sg := node.GetSetting(h.db, "cloud.security_group_id"); sg != "" {
			runReq.SecurityGroupIds = []*string{common.StringPtr(sg)}
		}
		if vpc := node.GetSetting(h.db, "cloud.vpc_id"); vpc != "" {
			runReq.VirtualPrivateCloud = &cvm.VirtualPrivateCloud{VpcId: common.StringPtr(vpc)}
		}

		resp, err := client.RunInstances(runReq)
		if err != nil {
			results = append(results, provisioned{NodeID: n.ID, Token: token})
			continue
		}
		instanceID := ""
		if len(resp.Response.InstanceIdSet) > 0 && resp.Response.InstanceIdSet[0] != nil {
			instanceID = *resp.Response.InstanceIdSet[0]
		}
		results = append(results, provisioned{NodeID: n.ID, Token: token, InstanceID: instanceID})
	}

	c.JSON(http.StatusOK, gin.H{"message": "开通请求已提交", "nodes": results})
}

type terminateReq struct {
	Region      string   `json:"region"`
	InstanceIDs []string `json:"instance_ids" binding:"required,min=1"`
}

// Terminate 销毁云主机实例
func (h *CloudHandler) Terminate(c *gin.Context) {
	var req terminateReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误: instance_ids 必填"})
		return
	}
	region := req.Region
	if region == "" {
		region = "ap-guangzhou"
	}
	client, err := h.newCvmClient(region)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	termReq := cvm.NewTerminateInstancesRequest()
	ids := make([]*string, 0, len(req.InstanceIDs))
	for _, id := range req.InstanceIDs {
		ids = append(ids, common.StringPtr(id))
	}
	termReq.InstanceIds = ids
	if _, err := client.TerminateInstances(termReq); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "销毁实例失败: " + err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "销毁请求已提交", "instance_ids": req.InstanceIDs})
}

// Instances 列出 tag instance-name=nextassets-scanner 的实例
func (h *CloudHandler) Instances(c *gin.Context) {
	region := c.DefaultQuery("region", "ap-guangzhou")
	client, err := h.newCvmClient(region)
	if err != nil {
		// 未配置腾讯云凭证时返回空列表(前端正常渲染,提示在配置里补凭证)
		c.JSON(http.StatusOK, gin.H{"instances": []any{}, "message": "未配置腾讯云凭证,请在系统设置中填写 cloud.secret_id / cloud.secret_key"})
		return
	}
	descReq := cvm.NewDescribeInstancesRequest()
	descReq.Limit = common.Int64Ptr(100)
	descReq.Filters = []*cvm.Filter{
		{Name: common.StringPtr("instance-name"), Values: []*string{common.StringPtr("nextassets-scanner")}},
	}
	resp, err := client.DescribeInstances(descReq)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询实例失败: " + err.Error()})
		return
	}
	out := make([]gin.H, 0, len(resp.Response.InstanceSet))
	for _, ins := range resp.Response.InstanceSet {
		privateIP, publicIP := "", ""
		if len(ins.PrivateIpAddresses) > 0 {
			privateIP = *ins.PrivateIpAddresses[0]
		}
		if len(ins.PublicIpAddresses) > 0 {
			publicIP = *ins.PublicIpAddresses[0]
		}
		out = append(out, gin.H{
			"instance_id":   *ins.InstanceId,
			"instance_name": *ins.InstanceName,
			"instance_type": *ins.InstanceType,
			"region":        region,
			"private_ip":    privateIP,
			"public_ip":     publicIP,
			"instance_state": func() string {
				if ins.InstanceState != nil {
					return *ins.InstanceState
				}
				return ""
			}(),
			"created_time": func() string {
				if ins.CreatedTime != nil {
					return *ins.CreatedTime
				}
				return ""
			}(),
		})
	}
	c.JSON(http.StatusOK, gin.H{"total": len(out), "items": out})
}

// buildCloudInit 生成 cloud-init 脚本：安装 docker 并常驻运行 scanner agent
func buildCloudInit(natsURL, nodeID, nodeToken, scannerImage string) string {
	return fmt.Sprintf(`#!/bin/bash
set -e
apt-get update -y
apt-get install -y docker.io
systemctl enable --now docker
docker rm -f nextassets-scanner 2>/dev/null || true
docker run -d --name nextassets-scanner --restart always --network host \
  -e NEXTASSETS_NATS_URL=%s \
  -e NEXTASSETS_NODE_ID=%s \
  -e NEXTASSETS_NODE_TOKEN=%s \
  %s
`, natsURL, nodeID, nodeToken, scannerImage)
}
