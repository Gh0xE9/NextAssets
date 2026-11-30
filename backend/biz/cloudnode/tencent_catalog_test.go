package cloudnode

import (
	"context"
	"strings"
	"testing"

	"github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common"
	cvm "github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/cvm/v20170312"
	vpc "github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/vpc/v20170312"
)

type mockTencentCVM struct {
	types  []*cvm.InstanceTypeQuotaItem
	images []*cvm.Image
}

func (m *mockTencentCVM) RunInstances(*cvm.RunInstancesRequest) (*cvm.RunInstancesResponse, error) {
	return nil, nil
}
func (m *mockTencentCVM) TerminateInstances(*cvm.TerminateInstancesRequest) (*cvm.TerminateInstancesResponse, error) {
	return nil, nil
}
func (m *mockTencentCVM) DescribeInstances(*cvm.DescribeInstancesRequest) (*cvm.DescribeInstancesResponse, error) {
	return cvm.NewDescribeInstancesResponse(), nil
}
func (m *mockTencentCVM) DescribeZoneInstanceConfigInfos(*cvm.DescribeZoneInstanceConfigInfosRequest) (*cvm.DescribeZoneInstanceConfigInfosResponse, error) {
	resp := cvm.NewDescribeZoneInstanceConfigInfosResponse()
	resp.Response = &cvm.DescribeZoneInstanceConfigInfosResponseParams{InstanceTypeQuotaSet: m.types}
	return resp, nil
}
func (m *mockTencentCVM) DescribeImages(*cvm.DescribeImagesRequest) (*cvm.DescribeImagesResponse, error) {
	resp := cvm.NewDescribeImagesResponse()
	resp.Response = &cvm.DescribeImagesResponseParams{ImageSet: m.images}
	return resp, nil
}

type mockTencentVPC struct {
	vpcs    []*vpc.Vpc
	subnets []*vpc.Subnet
	sgs     []*vpc.SecurityGroup
}

func (m *mockTencentVPC) DescribeVpcs(*vpc.DescribeVpcsRequest) (*vpc.DescribeVpcsResponse, error) {
	resp := vpc.NewDescribeVpcsResponse()
	resp.Response = &vpc.DescribeVpcsResponseParams{VpcSet: m.vpcs}
	return resp, nil
}
func (m *mockTencentVPC) DescribeSubnets(*vpc.DescribeSubnetsRequest) (*vpc.DescribeSubnetsResponse, error) {
	resp := vpc.NewDescribeSubnetsResponse()
	resp.Response = &vpc.DescribeSubnetsResponseParams{SubnetSet: m.subnets}
	return resp, nil
}
func (m *mockTencentVPC) DescribeSecurityGroups(*vpc.DescribeSecurityGroupsRequest) (*vpc.DescribeSecurityGroupsResponse, error) {
	resp := vpc.NewDescribeSecurityGroupsResponse()
	resp.Response = &vpc.DescribeSecurityGroupsResponseParams{SecurityGroupSet: m.sgs}
	return resp, nil
}

func TestTencentCatalogResolveLaunch(t *testing.T) {
	cvmAPI := &mockTencentCVM{
		types: []*cvm.InstanceTypeQuotaItem{
			{InstanceType: common.StringPtr("S5.MEDIUM2"), InstanceFamily: common.StringPtr("S5"), Cpu: common.Int64Ptr(2), Memory: common.Int64Ptr(2), Zone: common.StringPtr("ap-guangzhou-3"), Status: common.StringPtr("SELL"), InstanceChargeType: common.StringPtr("POSTPAID_BY_HOUR")},
			{InstanceType: common.StringPtr("S5.MEDIUM4"), InstanceFamily: common.StringPtr("S5"), Cpu: common.Int64Ptr(2), Memory: common.Int64Ptr(4), Zone: common.StringPtr("ap-guangzhou-3"), Status: common.StringPtr("SELL"), InstanceChargeType: common.StringPtr("POSTPAID_BY_HOUR")},
			{InstanceType: common.StringPtr("S5.LARGE8"), InstanceFamily: common.StringPtr("S5"), Cpu: common.Int64Ptr(4), Memory: common.Int64Ptr(8), Zone: common.StringPtr("ap-guangzhou-3"), Status: common.StringPtr("SOLD_OUT"), InstanceChargeType: common.StringPtr("POSTPAID_BY_HOUR")},
		},
		images: []*cvm.Image{
			{ImageId: common.StringPtr("img-focal"), OsName: common.StringPtr("Ubuntu 20.04"), ImageName: common.StringPtr("Ubuntu 20.04"), Architecture: common.StringPtr("x86_64"), ImageState: common.StringPtr("NORMAL"), IsSupportCloudinit: common.BoolPtr(true)},
			{ImageId: common.StringPtr("img-jammy"), OsName: common.StringPtr("Ubuntu 22.04"), ImageName: common.StringPtr("Ubuntu Server 22.04 LTS"), Architecture: common.StringPtr("x86_64"), ImageState: common.StringPtr("NORMAL"), IsSupportCloudinit: common.BoolPtr(true)},
		},
	}
	vpcAPI := &mockTencentVPC{
		vpcs: []*vpc.Vpc{
			{VpcId: common.StringPtr("vpc-other"), VpcName: common.StringPtr("other")},
			{VpcId: common.StringPtr("vpc-default"), VpcName: common.StringPtr("default"), IsDefault: common.BoolPtr(true)},
		},
		subnets: []*vpc.Subnet{
			{SubnetId: common.StringPtr("subnet-1"), VpcId: common.StringPtr("vpc-default"), Zone: common.StringPtr("ap-guangzhou-3"), IsDefault: common.BoolPtr(true)},
		},
		sgs: []*vpc.SecurityGroup{
			{SecurityGroupId: common.StringPtr("sg-default"), SecurityGroupName: common.StringPtr("default"), IsDefault: common.BoolPtr(true)},
		},
	}
	d := NewTencentDriverWithAPI(cvmAPI, vpcAPI, "ap-guangzhou")
	rules, err := d.ListHostRules(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, r := range rules {
		got[r.Rule] = r.InstanceType
	}
	if got["2C2G"] != "S5.MEDIUM2" || got["2C4G"] != "S5.MEDIUM4" {
		t.Fatalf("rules: %+v", rules)
	}
	if _, ok := got["4C8G"]; ok {
		t.Fatal("sold-out 4C8G must not be listed")
	}
	spec, err := d.ResolveLaunch(context.Background(), "2c2g", Spec{})
	if err != nil {
		t.Fatal(err)
	}
	if spec.InstanceType != "S5.MEDIUM2" || spec.ImageID != "img-jammy" || spec.VPCID != "vpc-default" || spec.SubnetID != "subnet-1" || spec.SecurityGroupID != "sg-default" || spec.Zone != "ap-guangzhou-3" {
		t.Fatalf("resolved: %+v", spec)
	}
}

func TestTencentCatalogMissingImage(t *testing.T) {
	cvmAPI := &mockTencentCVM{
		types: []*cvm.InstanceTypeQuotaItem{
			{InstanceType: common.StringPtr("S5.MEDIUM2"), InstanceFamily: common.StringPtr("S5"), Cpu: common.Int64Ptr(2), Memory: common.Int64Ptr(2), Zone: common.StringPtr("ap-guangzhou-3"), Status: common.StringPtr("SELL")},
		},
	}
	d := NewTencentDriverWithAPI(cvmAPI, &mockTencentVPC{}, "ap-guangzhou")
	_, err := d.ResolveLaunch(context.Background(), "2C2G", Spec{})
	if err == nil || !strings.Contains(err.Error(), "public Ubuntu image") {
		t.Fatalf("expected image error, got %v", err)
	}
}
