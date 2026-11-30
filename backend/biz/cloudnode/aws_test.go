package cloudnode

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/Gh0xE9/NextAssets/backend/biz/cloudaws"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	"github.com/aws/aws-sdk-go-v2/service/ec2/types"
)

type mockProvisionEC2 struct {
	run    *ec2.RunInstancesOutput
	runErr error
	term   []string
	list   *ec2.DescribeInstancesOutput
	types  *ec2.DescribeInstanceTypesOutput
	images *ec2.DescribeImagesOutput
	vpcs   *ec2.DescribeVpcsOutput
	subs   *ec2.DescribeSubnetsOutput
	sgs    *ec2.DescribeSecurityGroupsOutput
}

func (m *mockProvisionEC2) RunInstances(_ context.Context, in *ec2.RunInstancesInput, _ ...func(*ec2.Options)) (*ec2.RunInstancesOutput, error) {
	if m.runErr != nil {
		return nil, m.runErr
	}
	return m.run, nil
}

func (m *mockProvisionEC2) TerminateInstances(_ context.Context, in *ec2.TerminateInstancesInput, _ ...func(*ec2.Options)) (*ec2.TerminateInstancesOutput, error) {
	m.term = append(m.term, in.InstanceIds...)
	return &ec2.TerminateInstancesOutput{}, nil
}

func (m *mockProvisionEC2) DescribeInstances(_ context.Context, in *ec2.DescribeInstancesInput, _ ...func(*ec2.Options)) (*ec2.DescribeInstancesOutput, error) {
	if m.list == nil {
		return &ec2.DescribeInstancesOutput{}, nil
	}
	return m.list, nil
}

func (m *mockProvisionEC2) DescribeInstanceTypes(context.Context, *ec2.DescribeInstanceTypesInput, ...func(*ec2.Options)) (*ec2.DescribeInstanceTypesOutput, error) {
	if m.types == nil {
		return &ec2.DescribeInstanceTypesOutput{}, nil
	}
	return m.types, nil
}

func (m *mockProvisionEC2) DescribeImages(context.Context, *ec2.DescribeImagesInput, ...func(*ec2.Options)) (*ec2.DescribeImagesOutput, error) {
	if m.images == nil {
		return &ec2.DescribeImagesOutput{}, nil
	}
	return m.images, nil
}

func (m *mockProvisionEC2) DescribeVpcs(context.Context, *ec2.DescribeVpcsInput, ...func(*ec2.Options)) (*ec2.DescribeVpcsOutput, error) {
	if m.vpcs == nil {
		return &ec2.DescribeVpcsOutput{}, nil
	}
	return m.vpcs, nil
}

func (m *mockProvisionEC2) DescribeSubnets(context.Context, *ec2.DescribeSubnetsInput, ...func(*ec2.Options)) (*ec2.DescribeSubnetsOutput, error) {
	if m.subs == nil {
		return &ec2.DescribeSubnetsOutput{}, nil
	}
	return m.subs, nil
}

func (m *mockProvisionEC2) DescribeSecurityGroups(context.Context, *ec2.DescribeSecurityGroupsInput, ...func(*ec2.Options)) (*ec2.DescribeSecurityGroupsOutput, error) {
	if m.sgs == nil {
		return &ec2.DescribeSecurityGroupsOutput{}, nil
	}
	return m.sgs, nil
}

func TestAWSDriverMock(t *testing.T) {
	api := &mockProvisionEC2{
		run: &ec2.RunInstancesOutput{Instances: []types.Instance{{InstanceId: aws.String("i-abc")}}},
		list: &ec2.DescribeInstancesOutput{Reservations: []types.Reservation{{Instances: []types.Instance{{
			InstanceId:       aws.String("i-abc"),
			InstanceType:     types.InstanceTypeT3Medium,
			State:            &types.InstanceState{Name: types.InstanceStateNameRunning},
			PublicIpAddress:  aws.String("203.0.113.8"),
			PrivateIpAddress: aws.String("10.0.0.8"),
			Tags:             []types.Tag{{Key: aws.String("Name"), Value: aws.String("nextassets-scanner")}},
		}}}}},
	}
	d := NewAWSDriverWithAPI(api, "us-east-1")
	id, err := d.Provision(context.Background(), Spec{ImageID: "ami-123", InstanceType: "t3.medium", UserData: "#!/bin/bash\ntrue", Name: "nextassets-scanner"})
	if err != nil || id != "i-abc" {
		t.Fatalf("provision: %q %v", id, err)
	}
	items, err := d.List(context.Background())
	if err != nil || len(items) != 1 || items[0].PublicIP != "203.0.113.8" || items[0].InstanceState != "running" {
		t.Fatalf("list: %+v %v", items, err)
	}
	if err := d.Terminate(context.Background(), []string{"i-abc"}); err != nil {
		t.Fatal(err)
	}
	if strings.Join(api.term, ",") != "i-abc" {
		t.Fatalf("terminated: %v", api.term)
	}
}

func TestAWSDriverAgainstFakeEndpoint(t *testing.T) {
	const keyID = "AKIDTESTONLY00000000"
	var actions []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.Header.Get("Authorization"), "Credential="+keyID+"/") {
			http.Error(w, "bad signature", http.StatusForbidden)
			return
		}
		body, _ := io.ReadAll(r.Body)
		q, _ := url.ParseQuery(string(body))
		actions = append(actions, q.Get("Action"))
		w.Header().Set("Content-Type", "text/xml")
		switch q.Get("Action") {
		case "RunInstances":
			io.WriteString(w, `<RunInstancesResponse xmlns="http://ec2.amazonaws.com/doc/2016-11-15/"><requestId>1</requestId><instancesSet><item><instanceId>i-0test</instanceId><imageId>ami-123</imageId><instanceState><code>0</code><name>pending</name></instanceState><instanceType>t3.medium</instanceType></item></instancesSet></RunInstancesResponse>`)
		case "DescribeInstances":
			io.WriteString(w, `<DescribeInstancesResponse xmlns="http://ec2.amazonaws.com/doc/2016-11-15/"><requestId>2</requestId><reservationSet><item><reservationId>r-1</reservationId><instancesSet><item><instanceId>i-0test</instanceId><instanceState><code>16</code><name>running</name></instanceState><instanceType>t3.medium</instanceType><ipAddress>203.0.113.9</ipAddress><privateIpAddress>10.0.0.9</privateIpAddress><tagSet><item><key>Name</key><value>nextassets-scanner</value></item></tagSet></item></instancesSet></item></reservationSet></DescribeInstancesResponse>`)
		case "TerminateInstances":
			io.WriteString(w, `<TerminateInstancesResponse xmlns="http://ec2.amazonaws.com/doc/2016-11-15/"><requestId>3</requestId><instancesSet><item><instanceId>i-0test</instanceId><currentState><code>32</code><name>shutting-down</name></currentState><previousState><code>16</code><name>running</name></previousState></item></instancesSet></TerminateInstancesResponse>`)
		default:
			http.Error(w, "unexpected action", http.StatusBadRequest)
		}
	}))
	defer srv.Close()

	d := NewAWSDriver(cloudaws.Config{AccessKeyID: keyID, SecretAccessKey: "dummy-secret-for-tests", Endpoint: srv.URL}, "us-east-1")
	id, err := d.Provision(context.Background(), Spec{ImageID: "ami-123", InstanceType: "t3.medium", UserData: "#!/bin/bash\ntrue"})
	if err != nil || id != "i-0test" {
		t.Fatalf("provision via fake endpoint: %q %v", id, err)
	}
	items, err := d.List(context.Background())
	if err != nil || len(items) != 1 || items[0].InstanceID != "i-0test" || items[0].PublicIP != "203.0.113.9" {
		t.Fatalf("list via fake endpoint: %+v %v", items, err)
	}
	if err := d.Terminate(context.Background(), []string{"i-0test"}); err != nil {
		t.Fatal(err)
	}
	if strings.Join(actions, ",") != "RunInstances,DescribeInstances,TerminateInstances" {
		t.Errorf("unexpected call sequence: %v", actions)
	}
}

func TestAWSCatalogResolveLaunch(t *testing.T) {
	api := &mockProvisionEC2{
		types: &ec2.DescribeInstanceTypesOutput{InstanceTypes: []types.InstanceTypeInfo{
			{
				InstanceType: types.InstanceTypeT3Small,
				VCpuInfo:     &types.VCpuInfo{DefaultVCpus: aws.Int32(2)},
				MemoryInfo:   &types.MemoryInfo{SizeInMiB: aws.Int64(2048)},
			},
			{
				InstanceType: types.InstanceTypeT3Medium,
				VCpuInfo:     &types.VCpuInfo{DefaultVCpus: aws.Int32(2)},
				MemoryInfo:   &types.MemoryInfo{SizeInMiB: aws.Int64(4096)},
			},
		}},
		images: &ec2.DescribeImagesOutput{Images: []types.Image{
			{ImageId: aws.String("ami-old"), Name: aws.String("ubuntu/images/hvm-ssd/ubuntu-focal-20.04-amd64-server-1"), CreationDate: aws.String("2020-01-01T00:00:00.000Z")},
			{ImageId: aws.String("ami-jammy"), Name: aws.String("ubuntu/images/hvm-ssd-gp3/ubuntu-jammy-22.04-amd64-server-2"), CreationDate: aws.String("2024-06-01T00:00:00.000Z")},
		}},
		vpcs: &ec2.DescribeVpcsOutput{Vpcs: []types.Vpc{
			{VpcId: aws.String("vpc-other")},
			{VpcId: aws.String("vpc-default"), IsDefault: aws.Bool(true)},
		}},
		subs: &ec2.DescribeSubnetsOutput{Subnets: []types.Subnet{
			{SubnetId: aws.String("subnet-priv"), VpcId: aws.String("vpc-default")},
			{SubnetId: aws.String("subnet-pub"), VpcId: aws.String("vpc-default"), MapPublicIpOnLaunch: aws.Bool(true)},
		}},
		sgs: &ec2.DescribeSecurityGroupsOutput{SecurityGroups: []types.SecurityGroup{
			{GroupId: aws.String("sg-custom"), GroupName: aws.String("custom"), VpcId: aws.String("vpc-default")},
			{GroupId: aws.String("sg-default"), GroupName: aws.String("default"), VpcId: aws.String("vpc-default")},
		}},
	}
	d := NewAWSDriverWithAPI(api, "us-east-1")
	rules, err := d.ListHostRules(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, r := range rules {
		got[r.Rule] = r.InstanceType
	}
	if got["2C2G"] != "t3.small" || got["2C4G"] != "t3.medium" {
		t.Fatalf("rules: %+v", rules)
	}
	spec, err := d.ResolveLaunch(context.Background(), "2g2c", Spec{})
	if err != nil {
		t.Fatal(err)
	}
	if spec.InstanceType != "t3.small" || spec.ImageID != "ami-jammy" || spec.VPCID != "vpc-default" || spec.SubnetID != "subnet-pub" || spec.SecurityGroupID != "sg-default" {
		t.Fatalf("resolved: %+v", spec)
	}
}

func TestAWSCatalogMissingNetwork(t *testing.T) {
	api := &mockProvisionEC2{
		types: &ec2.DescribeInstanceTypesOutput{InstanceTypes: []types.InstanceTypeInfo{{
			InstanceType: types.InstanceTypeT3Small,
			VCpuInfo:     &types.VCpuInfo{DefaultVCpus: aws.Int32(2)},
			MemoryInfo:   &types.MemoryInfo{SizeInMiB: aws.Int64(2048)},
		}}},
		images: &ec2.DescribeImagesOutput{Images: []types.Image{{ImageId: aws.String("ami-jammy"), Name: aws.String("ubuntu/images/hvm-ssd/ubuntu-jammy-22.04-amd64-server")}}},
	}
	d := NewAWSDriverWithAPI(api, "us-east-1")
	_, err := d.ResolveLaunch(context.Background(), "2C2G", Spec{})
	if err == nil || !strings.Contains(err.Error(), "could not automatically resolve a VPC") {
		t.Fatalf("expected VPC error, got %v", err)
	}
}
