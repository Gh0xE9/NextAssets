package cloudnode

import (
	"context"
	"encoding/base64"
	"fmt"

	"github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common"
	"github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common/profile"
	cvm "github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/cvm/v20170312"
	vpc "github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/vpc/v20170312"
)

type tencentCVM interface {
	RunInstances(request *cvm.RunInstancesRequest) (*cvm.RunInstancesResponse, error)
	TerminateInstances(request *cvm.TerminateInstancesRequest) (*cvm.TerminateInstancesResponse, error)
	DescribeInstances(request *cvm.DescribeInstancesRequest) (*cvm.DescribeInstancesResponse, error)
	DescribeZoneInstanceConfigInfos(request *cvm.DescribeZoneInstanceConfigInfosRequest) (*cvm.DescribeZoneInstanceConfigInfosResponse, error)
	DescribeImages(request *cvm.DescribeImagesRequest) (*cvm.DescribeImagesResponse, error)
}

type tencentVPC interface {
	DescribeVpcs(request *vpc.DescribeVpcsRequest) (*vpc.DescribeVpcsResponse, error)
	DescribeSubnets(request *vpc.DescribeSubnetsRequest) (*vpc.DescribeSubnetsResponse, error)
	DescribeSecurityGroups(request *vpc.DescribeSecurityGroupsRequest) (*vpc.DescribeSecurityGroupsResponse, error)
}

type tencentDriver struct {
	client tencentCVM
	vpc    tencentVPC
	region string
}

func NewTencentDriver(secretID, secretKey, region string) (Driver, error) {
	if secretID == "" || secretKey == "" {
		return nil, fmt.Errorf("Tencent Cloud credentials are missing")
	}
	if region == "" {
		region = "ap-guangzhou"
	}
	cred := common.NewCredential(secretID, secretKey)
	cpf := profile.NewClientProfile()
	client, err := cvm.NewClient(cred, region, cpf)
	if err != nil {
		return nil, err
	}
	net, err := vpc.NewClient(cred, region, profile.NewClientProfile())
	if err != nil {
		return nil, err
	}
	return &tencentDriver{client: client, vpc: net, region: region}, nil
}

func NewTencentDriverWithAPI(cvmAPI tencentCVM, vpcAPI tencentVPC, region string) Driver {
	return &tencentDriver{client: cvmAPI, vpc: vpcAPI, region: region}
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
	runReq.InstanceChargeType = common.StringPtr("POSTPAID_BY_HOUR")
	runReq.InternetAccessible = &cvm.InternetAccessible{
		InternetChargeType:      common.StringPtr("TRAFFIC_POSTPAID_BY_HOUR"),
		InternetMaxBandwidthOut: common.Int64Ptr(100),
		PublicIpAssigned:        common.BoolPtr(true),
	}
	runReq.SystemDisk = &cvm.SystemDisk{DiskSize: common.Int64Ptr(20)}
	if spec.Zone != "" {
		runReq.Placement = &cvm.Placement{Zone: common.StringPtr(spec.Zone)}
	}
	if spec.UserData != "" {
		runReq.UserData = common.StringPtr(base64.StdEncoding.EncodeToString([]byte(spec.UserData)))
	}
	if spec.SecurityGroupID != "" {
		runReq.SecurityGroupIds = []*string{common.StringPtr(spec.SecurityGroupID)}
	}
	if spec.VPCID != "" {
		net := &cvm.VirtualPrivateCloud{VpcId: common.StringPtr(spec.VPCID)}
		if spec.SubnetID != "" {
			net.SubnetId = common.StringPtr(spec.SubnetID)
		}
		runReq.VirtualPrivateCloud = net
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
