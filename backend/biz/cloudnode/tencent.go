package cloudnode

import (
	"context"
	"encoding/base64"
	"fmt"

	"github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common"
	"github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common/profile"
	cvm "github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/cvm/v20170312"
)

type tencentDriver struct {
	client *cvm.Client
	region string
}

func NewTencentDriver(secretID, secretKey, region string) (Driver, error) {
	if secretID == "" || secretKey == "" {
		return nil, fmt.Errorf("Tencent Cloud credentials are missing")
	}
	if region == "" {
		region = "ap-guangzhou"
	}
	cpf := profile.NewClientProfile()
	client, err := cvm.NewClient(common.NewCredential(secretID, secretKey), region, cpf)
	if err != nil {
		return nil, err
	}
	return &tencentDriver{client: client, region: region}, nil
}

func (d *tencentDriver) Provision(_ context.Context, spec Spec) (string, error) {
	runReq := cvm.NewRunInstancesRequest()
	runReq.ImageId = common.StringPtr(spec.ImageID)
	runReq.InstanceType = common.StringPtr(spec.InstanceType)
	runReq.InstanceCount = common.Int64Ptr(1)
	name := spec.Name
	if name == "" {
		name = "nextassets-scanner"
	}
	runReq.InstanceName = common.StringPtr(name)
	if spec.UserData != "" {
		runReq.UserData = common.StringPtr(base64.StdEncoding.EncodeToString([]byte(spec.UserData)))
	}
	if spec.SecurityGroupID != "" {
		runReq.SecurityGroupIds = []*string{common.StringPtr(spec.SecurityGroupID)}
	}
	if spec.VPCID != "" {
		vpc := &cvm.VirtualPrivateCloud{VpcId: common.StringPtr(spec.VPCID)}
		if spec.SubnetID != "" {
			vpc.SubnetId = common.StringPtr(spec.SubnetID)
		}
		runReq.VirtualPrivateCloud = vpc
	}
	resp, err := d.client.RunInstances(runReq)
	if err != nil {
		return "", err
	}
	if resp != nil && resp.Response != nil && len(resp.Response.InstanceIdSet) > 0 && resp.Response.InstanceIdSet[0] != nil {
		return *resp.Response.InstanceIdSet[0], nil
	}
	return "", nil
}

func (d *tencentDriver) Terminate(_ context.Context, instanceIDs []string) error {
	if len(instanceIDs) == 0 {
		return nil
	}
	req := cvm.NewTerminateInstancesRequest()
	ids := make([]*string, 0, len(instanceIDs))
	for _, id := range instanceIDs {
		ids = append(ids, common.StringPtr(id))
	}
	req.InstanceIds = ids
	_, err := d.client.TerminateInstances(req)
	return err
}

func (d *tencentDriver) List(_ context.Context) ([]Instance, error) {
	req := cvm.NewDescribeInstancesRequest()
	req.Limit = common.Int64Ptr(100)
	req.Filters = []*cvm.Filter{
		{Name: common.StringPtr("instance-name"), Values: []*string{common.StringPtr("nextassets-scanner")}},
	}
	resp, err := d.client.DescribeInstances(req)
	if err != nil {
		return nil, err
	}
	var out []Instance
	if resp == nil || resp.Response == nil {
		return out, nil
	}
	for _, ins := range resp.Response.InstanceSet {
		it := Instance{Region: d.region, Provider: "tencent"}
		if ins.InstanceId != nil {
			it.InstanceID = *ins.InstanceId
		}
		if ins.InstanceName != nil {
			it.InstanceName = *ins.InstanceName
		}
		if ins.InstanceType != nil {
			it.InstanceType = *ins.InstanceType
		}
		if ins.InstanceState != nil {
			it.InstanceState = *ins.InstanceState
		}
		if len(ins.PrivateIpAddresses) > 0 && ins.PrivateIpAddresses[0] != nil {
			it.PrivateIP = *ins.PrivateIpAddresses[0]
		}
		if len(ins.PublicIpAddresses) > 0 && ins.PublicIpAddresses[0] != nil {
			it.PublicIP = *ins.PublicIpAddresses[0]
		}
		if ins.CreatedTime != nil {
			it.CreatedTime = *ins.CreatedTime
		}
		out = append(out, it)
	}
	return out, nil
}
