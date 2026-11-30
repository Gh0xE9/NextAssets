package cloudnode

import (
	"context"
	"encoding/base64"

	"github.com/Gh0xE9/NextAssets/backend/biz/cloudaws"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	"github.com/aws/aws-sdk-go-v2/service/ec2/types"
)

type EC2ProvisionAPI interface {
	RunInstances(ctx context.Context, in *ec2.RunInstancesInput, optFns ...func(*ec2.Options)) (*ec2.RunInstancesOutput, error)
	TerminateInstances(ctx context.Context, in *ec2.TerminateInstancesInput, optFns ...func(*ec2.Options)) (*ec2.TerminateInstancesOutput, error)
	DescribeInstances(ctx context.Context, in *ec2.DescribeInstancesInput, optFns ...func(*ec2.Options)) (*ec2.DescribeInstancesOutput, error)
	DescribeInstanceTypes(ctx context.Context, in *ec2.DescribeInstanceTypesInput, optFns ...func(*ec2.Options)) (*ec2.DescribeInstanceTypesOutput, error)
	DescribeImages(ctx context.Context, in *ec2.DescribeImagesInput, optFns ...func(*ec2.Options)) (*ec2.DescribeImagesOutput, error)
	DescribeVpcs(ctx context.Context, in *ec2.DescribeVpcsInput, optFns ...func(*ec2.Options)) (*ec2.DescribeVpcsOutput, error)
	DescribeSubnets(ctx context.Context, in *ec2.DescribeSubnetsInput, optFns ...func(*ec2.Options)) (*ec2.DescribeSubnetsOutput, error)
	DescribeSecurityGroups(ctx context.Context, in *ec2.DescribeSecurityGroupsInput, optFns ...func(*ec2.Options)) (*ec2.DescribeSecurityGroupsOutput, error)
}

type awsDriver struct {
	api    EC2ProvisionAPI
	region string
}

func NewAWSDriver(cfg cloudaws.Config, region string) Driver {
	return NewAWSDriverWithAPI(cloudaws.NewEC2Factory(cfg)(region), region)
}

func NewAWSDriverWithAPI(api EC2ProvisionAPI, region string) Driver {
	return &awsDriver{api: api, region: region}
}

func (d *awsDriver) Provision(ctx context.Context, spec Spec) (string, error) {
	name := spec.Name
	if name == "" {
		name = "nextassets-scanner"
	}
	in := &ec2.RunInstancesInput{
		ImageId:      aws.String(spec.ImageID),
		InstanceType: types.InstanceType(spec.InstanceType),
		MinCount:     aws.Int32(1),
		MaxCount:     aws.Int32(1),
		TagSpecifications: []types.TagSpecification{{
			ResourceType: types.ResourceTypeInstance,
			Tags: []types.Tag{
				{Key: aws.String("Name"), Value: aws.String(name)},
				{Key: aws.String("nextassets"), Value: aws.String("scanner")},
			},
		}},
	}
	if spec.UserData != "" {
		in.UserData = aws.String(base64.StdEncoding.EncodeToString([]byte(spec.UserData)))
	}
	if spec.SubnetID != "" {
		ni := types.InstanceNetworkInterfaceSpecification{
			DeviceIndex:              aws.Int32(0),
			SubnetId:                 aws.String(spec.SubnetID),
			AssociatePublicIpAddress: aws.Bool(true),
		}
		if spec.SecurityGroupID != "" {
			ni.Groups = []string{spec.SecurityGroupID}
		}
		in.NetworkInterfaces = []types.InstanceNetworkInterfaceSpecification{ni}
	} else {
		if spec.SecurityGroupID != "" {
			in.SecurityGroupIds = []string{spec.SecurityGroupID}
		}
	}
	out, err := d.api.RunInstances(ctx, in)
	if err != nil {
		return "", err
	}
	if out != nil && len(out.Instances) > 0 {
		return aws.ToString(out.Instances[0].InstanceId), nil
	}
	return "", nil
}

func (d *awsDriver) Terminate(ctx context.Context, instanceIDs []string) error {
	if len(instanceIDs) == 0 {
		return nil
	}
	_, err := d.api.TerminateInstances(ctx, &ec2.TerminateInstancesInput{InstanceIds: instanceIDs})
	return err
}

func (d *awsDriver) List(ctx context.Context) ([]Instance, error) {
	in := &ec2.DescribeInstancesInput{
		Filters: []types.Filter{{
			Name:   aws.String("tag:Name"),
			Values: []string{"nextassets-scanner"},
		}},
	}
	var out []Instance
	p := ec2.NewDescribeInstancesPaginator(d.api, in)
	for p.HasMorePages() {
		page, err := p.NextPage(ctx)
		if err != nil {
			return nil, err
		}
		for _, res := range page.Reservations {
			for _, inst := range res.Instances {
				state := ""
				if inst.State != nil {
					state = string(inst.State.Name)
				}
				if state == "terminated" || state == "shutting-down" {
					continue
				}
				name := ""
				for _, t := range inst.Tags {
					if aws.ToString(t.Key) == "Name" {
						name = aws.ToString(t.Value)
					}
				}
				out = append(out, Instance{
					Provider:      "aws",
					InstanceID:    aws.ToString(inst.InstanceId),
					InstanceName:  name,
					InstanceType:  string(inst.InstanceType),
					InstanceState: state,
					PrivateIP:     aws.ToString(inst.PrivateIpAddress),
					PublicIP:      aws.ToString(inst.PublicIpAddress),
					Region:        d.region,
				})
			}
		}
	}
	return out, nil
}
