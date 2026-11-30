package v1

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"os"
	"strings"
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
	h.registerAWSRoutes(r)
}

func (h *CloudHandler) cloudCreds() (secretID, secretKey string, ok bool) {
	secretID = node.GetSetting(h.db, "cloud.secret_id")
	secretKey = node.GetSetting(h.db, "cloud.secret_key")
	return secretID, secretKey, secretID != "" && secretKey != ""
}

func (h *CloudHandler) newCvmClient(region string) (*cvm.Client, error) {
	id, key, ok := h.cloudCreds()
	if !ok {
		return nil, fmt.Errorf("Tencent Cloud credentials are missing; set cloud.secret_id / cloud.secret_key in System Settings")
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
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters"})
		return
	}
	if _, _, ok := h.cloudCreds(); !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Tencent Cloud credentials are missing; set cloud.secret_id / cloud.secret_key in System Settings"})
		return
	}
	region := req.Region
	if region == "" {
		region = node.GetSetting(h.db, "cloud.region")
	}
	publicNATS := node.GetSetting(h.db, "platform.public_nats_url")
	if publicNATS == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "platform.public_nats_url is not set (scanner agents need a reachable NATS address); fill it in under System Settings"})
		return
	}
	imageID := node.GetSetting(h.db, "cloud.image_id")
	scannerImage := req.ScannerImage
	if scannerImage == "" {
		scannerImage = node.GetSetting(h.db, "scanner.image")
	}
	// 这些值会写进新主机上以 root 执行的脚本:先严格校验格式
	if !ValidateImageRef(scannerImage) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid scanner image"})
		return
	}
	if !ValidateNATSURL(publicNATS) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid platform.public_nats_url"})
		return
	}
	if req.Count < 1 || req.Count > 20 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "The instance count must be between 1 and 20"})
		return
	}

	client, err := h.newCvmClient(region)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	type provisioned struct {
		NodeID     uint   `json:"node_id"`
		Token      string `json:"token,omitempty"`
		InstanceID string `json:"instance_id,omitempty"`
		Error      string `json:"error,omitempty"`
	}
	results := make([]provisioned, 0, req.Count)

	for i := int64(0); i < req.Count; i++ {
		token, tokenHash, err := node.NewNodeToken()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to generate the node token"})
			return
		}
		n := node.ScannerNode{Name: fmt.Sprintf("cloud-%s-%d-%d", region, time.Now().Unix(), i+1), Region: region, Token: tokenHash, Status: "unknown"}
		if err := h.db.Create(&n).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create the node record"})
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
			// 开通失败:回收刚建的节点记录,避免留下永远离线的空节点
			h.db.Delete(&node.ScannerNode{}, n.ID)
			results = append(results, provisioned{NodeID: 0, Error: cloudErr(err)})
			continue
		}
		instanceID := ""
		if len(resp.Response.InstanceIdSet) > 0 && resp.Response.InstanceIdSet[0] != nil {
			instanceID = *resp.Response.InstanceIdSet[0]
		}
		results = append(results, provisioned{NodeID: n.ID, Token: token, InstanceID: instanceID})
	}

	c.JSON(http.StatusOK, gin.H{"message": "Provisioning request submitted", "nodes": results})
}

type terminateReq struct {
	Region      string   `json:"region"`
	InstanceIDs []string `json:"instance_ids" binding:"required,min=1"`
}

// Terminate 销毁云主机实例
func (h *CloudHandler) Terminate(c *gin.Context) {
	var req terminateReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters: instance_ids is required"})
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
		c.JSON(http.StatusInternalServerError, gin.H{"error": cloudErr(err)})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Termination request submitted", "instance_ids": req.InstanceIDs})
}

// Instances 列出 tag instance-name=nextassets-scanner 的实例
func (h *CloudHandler) Instances(c *gin.Context) {
	region := c.DefaultQuery("region", "ap-guangzhou")
	client, err := h.newCvmClient(region)
	if err != nil {
		// 未配置腾讯云凭证时返回空列表(前端正常渲染,提示在配置里补凭证)
		c.JSON(http.StatusOK, gin.H{"total": 0, "items": []any{}, "configured": false, "message": "Tencent Cloud credentials are not configured; fill in SecretId / SecretKey in System Settings"})
		return
	}
	descReq := cvm.NewDescribeInstancesRequest()
	descReq.Limit = common.Int64Ptr(100)
	descReq.Filters = []*cvm.Filter{
		{Name: common.StringPtr("instance-name"), Values: []*string{common.StringPtr("nextassets-scanner")}},
	}
	resp, err := client.DescribeInstances(descReq)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": cloudErr(err)})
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
	c.JSON(http.StatusOK, gin.H{"total": len(out), "items": out, "configured": true})
}

// shellQuote 单引号转义,保证值在 bash 中按字面量处理
func shellQuote(v string) string {
	return "'" + strings.ReplaceAll(v, "'", `'"'"'`) + "'"
}

// cloudErr 只返回云厂商错误码,不回显完整上游响应
func cloudErr(err error) string {
	msg := err.Error()
	if i := strings.Index(msg, "Code="); i >= 0 {
		code := msg[i+5:]
		if j := strings.IndexAny(code, ", "); j >= 0 {
			code = code[:j]
		}
		return "Cloud API call failed: " + code
	}
	return "Cloud API call failed"
}

// buildCloudInit 生成 cloud-init 脚本：安装 docker 并常驻运行 scanner agent。
// 所有参数先经过格式校验,再以单引号转义写入 env 文件,脚本只引用该文件。
func buildCloudInit(natsURL, nodeID, nodeToken, scannerImage string) string {
	natsToken := os.Getenv("NEXTASSETS_NATS_TOKEN")
	if node.PerNodeNATS() {
		natsToken = "" // 节点级凭据模式:节点用 node-<id> + 节点 Token 登录 NATS,不下发共享 token
	}
	var env strings.Builder
	fmt.Fprintf(&env, "NEXTASSETS_NATS_URL=%s\n", natsURL)
	fmt.Fprintf(&env, "NEXTASSETS_NODE_ID=%s\n", nodeID)
	fmt.Fprintf(&env, "NEXTASSETS_NODE_TOKEN=%s\n", nodeToken)
	if natsToken != "" {
		fmt.Fprintf(&env, "NEXTASSETS_NATS_TOKEN=%s\n", natsToken)
	}
	return fmt.Sprintf(`#!/bin/bash
set -euo pipefail
apt-get update -y
apt-get install -y docker.io
systemctl enable --now docker
install -d -m 700 /etc/nextassets
umask 077
printf %%b %s > /etc/nextassets/scanner.env
docker rm -f nextassets-scanner 2>/dev/null || true
docker run -d --name nextassets-scanner --restart always --network host \
  --env-file /etc/nextassets/scanner.env \
  %s agent
`, shellQuote(env.String()), shellQuote(scannerImage))
}
