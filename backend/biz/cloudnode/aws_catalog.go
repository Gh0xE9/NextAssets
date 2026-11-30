package cloudnode

import (
	"context"
	"fmt"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	"github.com/aws/aws-sdk-go-v2/service/ec2/types"
)

func (d *awsDriver) ListHostRules(ctx context.Context) ([]HostRule, error) {
	offers, err := d.listOffers(ctx)
	if err != nil {
		return nil, err
	}
	rules := GroupOffers(offers, "")
	for i := range rules {
		rules[i].Provider = "aws"
		rules[i].Region = d.region
	}
	return rules, nil
}

func (d *awsDriver) ResolveLaunch(ctx context.Context, rule string, hints Spec) (Spec, error) {
	cpu, mem, ok := ParseHostRule(rule)
	if !ok {
		return Spec{}, fmt.Errorf("invalid host rule %q; use a form such as 2C2G or 2g2c", rule)
	}
	rule = FormatHostRule(cpu, mem)
	offers, err := d.listOffers(ctx)
	if err != nil {
		return Spec{}, err
	}
	var match []typeOffer
	for _, o := range offers {
		if SameHostRule(rule, o.CPU, o.Memory) {
			match = append(match, o)
		}
	}
	if len(match) == 0 {
		return Spec{}, fmt.Errorf("no available AWS instance type matching %s in %s", rule, d.region)
	}
	best := PickOffer(match, hints.InstanceType)
	spec := hints
	spec.InstanceType = best.Type
	spec.Zone = best.Zone
	spec.HostRule = rule
	spec.Region = d.region
	if spec.ImageID == "" {
		img, err := d.pickUbuntuAMI(ctx)
		if err != nil {
			return Spec{}, err
		}
		spec.ImageID = img
	}
	if spec.SubnetID == "" || spec.SecurityGroupID == "" || spec.VPCID == "" {
		vpcID, subnetID, sg, err := d.pickNetwork(ctx, spec.VPCID, spec.SubnetID, spec.SecurityGroupID)
		if err != nil {
			return Spec{}, err
		}
		spec.VPCID, spec.SubnetID, spec.SecurityGroupID = vpcID, subnetID, sg
	}
	return spec, nil
}

func (d *awsDriver) listOffers(ctx context.Context) ([]typeOffer, error) {
	in := &ec2.DescribeInstanceTypesInput{
		Filters: []types.Filter{
			{Name: aws.String("current-generation"), Values: []string{"true"}},
			{Name: aws.String("processor-info.supported-architecture"), Values: []string{"x86_64"}},
			{Name: aws.String("bare-metal"), Values: []string{"false"}},
		},
	}
	var out []typeOffer
	p := ec2.NewDescribeInstanceTypesPaginator(d.api, in)
	for p.HasMorePages() {
		page, err := p.NextPage(ctx)
		if err != nil {
			return nil, err
		}
		for _, it := range page.InstanceTypes {
			typ := string(it.InstanceType)
			if typ == "" || strings.Contains(typ, "metal") {
				continue
			}
			if it.GpuInfo != nil && len(it.GpuInfo.Gpus) > 0 {
				continue
			}
			cpu := 0
			if it.VCpuInfo != nil && it.VCpuInfo.DefaultVCpus != nil {
				cpu = int(*it.VCpuInfo.DefaultVCpus)
			}
			mem := 0.0
			if it.MemoryInfo != nil && it.MemoryInfo.SizeInMiB != nil {
				mem = MemoryGiBFromMiB(*it.MemoryInfo.SizeInMiB)
			}
			if !SuitableHost(cpu, mem, 0) {
				continue
			}
			out = append(out, typeOffer{
				Type:   typ,
				Family: strings.Split(typ, ".")[0],
				CPU:    cpu,
				Memory: mem,
				Score:  PreferInstanceType("aws", "", typ),
			})
		}
	}
	return out, nil
}

func (d *awsDriver) pickUbuntuAMI(ctx context.Context) (string, error) {
	out, err := d.api.DescribeImages(ctx, &ec2.DescribeImagesInput{
		Owners: []string{"099720109477"},
		Filters: []types.Filter{
			{Name: aws.String("name"), Values: []string{"ubuntu/images/hvm-ssd*/ubuntu-*-amd64-server-*"}},
			{Name: aws.String("state"), Values: []string{"available"}},
			{Name: aws.String("architecture"), Values: []string{"x86_64"}},
			{Name: aws.String("virtualization-type"), Values: []string{"hvm"}},
			{Name: aws.String("root-device-type"), Values: []string{"ebs"}},
		},
	})
	if err != nil {
		return "", err
	}
	if out == nil || len(out.Images) == 0 {
		return "", MissingLaunchError("a public Ubuntu AMI")
	}
	var best *types.Image
	bestScore := -1
	for i := range out.Images {
		img := &out.Images[i]
		name := strings.ToLower(aws.ToString(img.Name) + " " + aws.ToString(img.Description))
		if aws.ToString(img.ImageId) == "" {
			continue
		}
		score := 0
		switch {
		case strings.Contains(name, "22.04") || strings.Contains(name, "jammy"):
			score = 40
		case strings.Contains(name, "24.04") || strings.Contains(name, "noble"):
			score = 30
		case strings.Contains(name, "20.04") || strings.Contains(name, "focal"):
			score = 20
		default:
			score = 5
		}
		created := aws.ToString(img.CreationDate)
		if best == nil || score > bestScore || (score == bestScore && created > aws.ToString(best.CreationDate)) {
			best = img
			bestScore = score
		}
	}
	if best == nil {
		return "", MissingLaunchError("a public Ubuntu AMI")
	}
	return aws.ToString(best.ImageId), nil
}

func (d *awsDriver) pickNetwork(ctx context.Context, vpcID, subnetID, sgID string) (string, string, string, error) {
	if vpcID == "" {
		out, err := d.api.DescribeVpcs(ctx, &ec2.DescribeVpcsInput{})
		if err != nil {
			return "", "", "", err
		}
		if out == nil || len(out.Vpcs) == 0 {
			return "", "", "", MissingLaunchError("a VPC")
		}
		var chosen *types.Vpc
		for i := range out.Vpcs {
			v := &out.Vpcs[i]
			if aws.ToBool(v.IsDefault) {
				chosen = v
				break
			}
		}
		if chosen == nil {
			chosen = &out.Vpcs[0]
		}
		vpcID = aws.ToString(chosen.VpcId)
		if vpcID == "" {
			return "", "", "", MissingLaunchError("a VPC")
		}
	}
	if subnetID == "" {
		out, err := d.api.DescribeSubnets(ctx, &ec2.DescribeSubnetsInput{
			Filters: []types.Filter{{Name: aws.String("vpc-id"), Values: []string{vpcID}}},
		})
		if err != nil {
			return "", "", "", err
		}
		if out == nil || len(out.Subnets) == 0 {
			return "", "", "", MissingLaunchError("a subnet")
		}
		var chosen *types.Subnet
		for i := range out.Subnets {
			s := &out.Subnets[i]
			if aws.ToBool(s.MapPublicIpOnLaunch) || aws.ToBool(s.DefaultForAz) {
				chosen = s
				break
			}
		}
		if chosen == nil {
			chosen = &out.Subnets[0]
		}
		subnetID = aws.ToString(chosen.SubnetId)
		if subnetID == "" {
			return "", "", "", MissingLaunchError("a subnet")
		}
	}
	if sgID == "" {
		out, err := d.api.DescribeSecurityGroups(ctx, &ec2.DescribeSecurityGroupsInput{
			Filters: []types.Filter{{Name: aws.String("vpc-id"), Values: []string{vpcID}}},
		})
		if err != nil {
			return "", "", "", err
		}
		if out == nil || len(out.SecurityGroups) == 0 {
			return "", "", "", MissingLaunchError("a security group")
		}
		var chosen *types.SecurityGroup
		for i := range out.SecurityGroups {
			g := &out.SecurityGroups[i]
			if aws.ToString(g.GroupName) == "default" {
				chosen = g
				break
			}
		}
		if chosen == nil {
			chosen = &out.SecurityGroups[0]
		}
		sgID = aws.ToString(chosen.GroupId)
		if sgID == "" {
			return "", "", "", MissingLaunchError("a security group")
		}
	}
	return vpcID, subnetID, sgID, nil
}
