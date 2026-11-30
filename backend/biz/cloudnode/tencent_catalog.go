package cloudnode

import (
	"context"
	"fmt"
	"strings"

	"github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common"
	cvm "github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/cvm/v20170312"
	vpc "github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/vpc/v20170312"
)

func (d *tencentDriver) ListHostRules(_ context.Context) ([]HostRule, error) {
	offers, err := d.listOffers()
	if err != nil {
		return nil, err
	}
	rules := GroupOffers(offers, "")
	for i := range rules {
		rules[i].Provider = "tencent"
		rules[i].Region = d.region
	}
	return rules, nil
}

func (d *tencentDriver) ResolveLaunch(_ context.Context, rule string, hints Spec) (Spec, error) {
	cpu, mem, ok := ParseHostRule(rule)
	if !ok {
		return Spec{}, fmt.Errorf("invalid host rule %q; use a form such as 2C2G or 2g2c", rule)
	}
	rule = FormatHostRule(cpu, mem)
	offers, err := d.listOffers()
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
		return Spec{}, fmt.Errorf("no sellable Tencent Cloud host matching %s is available in %s", rule, d.region)
	}
	best := PickOffer(match, hints.InstanceType)
	spec := hints
	spec.InstanceType = best.Type
	spec.Zone = best.Zone
	spec.HostRule = rule
	spec.Region = d.region
	if spec.ImageID == "" {
		img, err := d.pickUbuntuImage()
		if err != nil {
			return Spec{}, err
		}
		spec.ImageID = img
	}
	if spec.VPCID == "" || spec.SubnetID == "" || spec.SecurityGroupID == "" {
		vpcID, subnetID, sg, err := d.pickNetwork(spec.Zone, spec.VPCID, spec.SubnetID, spec.SecurityGroupID)
		if err != nil {
			return Spec{}, err
		}
		spec.VPCID, spec.SubnetID, spec.SecurityGroupID = vpcID, subnetID, sg
	}
	return spec, nil
}

func (d *tencentDriver) listOffers() ([]typeOffer, error) {
	req := cvm.NewDescribeZoneInstanceConfigInfosRequest()
	req.Filters = []*cvm.Filter{
		{Name: common.StringPtr("instance-charge-type"), Values: []*string{common.StringPtr("POSTPAID_BY_HOUR")}},
	}
	resp, err := d.client.DescribeZoneInstanceConfigInfos(req)
	if err != nil {
		return nil, err
	}
	var out []typeOffer
	if resp == nil || resp.Response == nil {
		return out, nil
	}
	for _, it := range resp.Response.InstanceTypeQuotaSet {
		if it == nil || it.Status == nil || strings.ToUpper(*it.Status) != "SELL" {
			continue
		}
		if it.InstanceType == nil || it.Cpu == nil || it.Memory == nil {
			continue
		}
		cpu := int(*it.Cpu)
		mem := float64(*it.Memory)
		if !SuitableHost(cpu, mem, 0) {
			continue
		}
		family := ""
		if it.InstanceFamily != nil {
			family = *it.InstanceFamily
		}
		zone := ""
		if it.Zone != nil {
			zone = *it.Zone
		}
		out = append(out, typeOffer{
			Type:   *it.InstanceType,
			Family: family,
			Zone:   zone,
			CPU:    cpu,
			Memory: mem,
			Score:  PreferInstanceType("tencent", family, *it.InstanceType),
		})
	}
	return out, nil
}

func (d *tencentDriver) pickUbuntuImage() (string, error) {
	req := cvm.NewDescribeImagesRequest()
	req.Limit = common.Uint64Ptr(100)
	req.Filters = []*cvm.Filter{
		{Name: common.StringPtr("image-type"), Values: []*string{common.StringPtr("PUBLIC_IMAGE")}},
		{Name: common.StringPtr("platform"), Values: []*string{common.StringPtr("Ubuntu")}},
	}
	resp, err := d.client.DescribeImages(req)
	if err != nil {
		return "", err
	}
	if resp == nil || resp.Response == nil || len(resp.Response.ImageSet) == 0 {
		return "", MissingLaunchError("a public Ubuntu image")
	}
	var best *cvm.Image
	bestScore := -1
	for _, img := range resp.Response.ImageSet {
		if img == nil || img.ImageId == nil {
			continue
		}
		if img.ImageState != nil && strings.ToUpper(*img.ImageState) != "NORMAL" {
			continue
		}
		if img.Architecture != nil && !strings.EqualFold(*img.Architecture, "x86_64") {
			continue
		}
		if img.ImageDeprecated != nil && *img.ImageDeprecated {
			continue
		}
		score := 0
		name := strings.ToLower(deref(img.OsName) + " " + deref(img.ImageName))
		switch {
		case strings.Contains(name, "24.04"):
			score = 30
		case strings.Contains(name, "22.04"):
			score = 40
		case strings.Contains(name, "20.04"):
			score = 20
		default:
			score = 10
		}
		if img.IsSupportCloudinit != nil && *img.IsSupportCloudinit {
			score += 5
		}
		if score > bestScore {
			bestScore = score
			best = img
		}
	}
	if best == nil {
		return "", MissingLaunchError("a public Ubuntu image")
	}
	return *best.ImageId, nil
}

func (d *tencentDriver) pickNetwork(zone, vpcID, subnetID, sgID string) (string, string, string, error) {
	if d.vpc == nil {
		return "", "", "", MissingLaunchError("a VPC, subnet and security group")
	}
	if vpcID == "" {
		req := vpc.NewDescribeVpcsRequest()
		req.Limit = common.StringPtr("100")
		resp, err := d.vpc.DescribeVpcs(req)
		if err != nil {
			return "", "", "", err
		}
		if resp == nil || resp.Response == nil || len(resp.Response.VpcSet) == 0 {
			return "", "", "", MissingLaunchError("a VPC")
		}
		var chosen *vpc.Vpc
		for _, v := range resp.Response.VpcSet {
			if v != nil && v.IsDefault != nil && *v.IsDefault {
				chosen = v
				break
			}
		}
		if chosen == nil {
			chosen = resp.Response.VpcSet[0]
		}
		if chosen == nil || chosen.VpcId == nil {
			return "", "", "", MissingLaunchError("a VPC")
		}
		vpcID = *chosen.VpcId
	}
	if subnetID == "" {
		req := vpc.NewDescribeSubnetsRequest()
		req.Limit = common.StringPtr("100")
		req.Filters = []*vpc.Filter{
			{Name: common.StringPtr("vpc-id"), Values: []*string{common.StringPtr(vpcID)}},
		}
		if zone != "" {
			req.Filters = append(req.Filters, &vpc.Filter{Name: common.StringPtr("zone"), Values: []*string{common.StringPtr(zone)}})
		}
		resp, err := d.vpc.DescribeSubnets(req)
		if err != nil {
			return "", "", "", err
		}
		if (resp == nil || resp.Response == nil || len(resp.Response.SubnetSet) == 0) && zone != "" {
			req.Filters = []*vpc.Filter{{Name: common.StringPtr("vpc-id"), Values: []*string{common.StringPtr(vpcID)}}}
			resp, err = d.vpc.DescribeSubnets(req)
			if err != nil {
				return "", "", "", err
			}
		}
		if resp == nil || resp.Response == nil || len(resp.Response.SubnetSet) == 0 {
			return "", "", "", MissingLaunchError("a subnet")
		}
		var chosen *vpc.Subnet
		for _, s := range resp.Response.SubnetSet {
			if s != nil && s.IsDefault != nil && *s.IsDefault {
				chosen = s
				break
			}
		}
		if chosen == nil {
			chosen = resp.Response.SubnetSet[0]
		}
		if chosen == nil || chosen.SubnetId == nil {
			return "", "", "", MissingLaunchError("a subnet")
		}
		subnetID = *chosen.SubnetId
		if zone == "" && chosen.Zone != nil {
			zone = *chosen.Zone
		}
	}
	if sgID == "" {
		req := vpc.NewDescribeSecurityGroupsRequest()
		req.Limit = common.StringPtr("100")
		resp, err := d.vpc.DescribeSecurityGroups(req)
		if err != nil {
			return "", "", "", err
		}
		if resp == nil || resp.Response == nil || len(resp.Response.SecurityGroupSet) == 0 {
			return "", "", "", MissingLaunchError("a security group")
		}
		var chosen *vpc.SecurityGroup
		for _, g := range resp.Response.SecurityGroupSet {
			if g != nil && g.IsDefault != nil && *g.IsDefault {
				chosen = g
				break
			}
		}
		if chosen == nil {
			chosen = resp.Response.SecurityGroupSet[0]
		}
		if chosen == nil || chosen.SecurityGroupId == nil {
			return "", "", "", MissingLaunchError("a security group")
		}
		sgID = *chosen.SecurityGroupId
	}
	return vpcID, subnetID, sgID, nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
