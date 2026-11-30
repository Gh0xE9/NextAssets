package cloudaws

import (
	"context"
	"fmt"
	"net/url"
	"sort"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	"github.com/aws/aws-sdk-go-v2/service/ec2/types"
)

type EC2API interface {
	DescribeInstances(ctx context.Context, in *ec2.DescribeInstancesInput, optFns ...func(*ec2.Options)) (*ec2.DescribeInstancesOutput, error)
	DescribeAddresses(ctx context.Context, in *ec2.DescribeAddressesInput, optFns ...func(*ec2.Options)) (*ec2.DescribeAddressesOutput, error)
	DescribeRegions(ctx context.Context, in *ec2.DescribeRegionsInput, optFns ...func(*ec2.Options)) (*ec2.DescribeRegionsOutput, error)
}

type Config struct {
	AccessKeyID     string
	SecretAccessKey string
	SessionToken    string
	Regions         []string

	Endpoint string
}

type ClientFactory func(region string) EC2API

func NewClientFactory(c Config) ClientFactory {
	return func(region string) EC2API { return NewEC2Factory(c)(region) }
}

func NewEC2Factory(c Config) func(region string) *ec2.Client {
	creds := aws.NewCredentialsCache(credentials.NewStaticCredentialsProvider(c.AccessKeyID, c.SecretAccessKey, c.SessionToken))
	return func(region string) *ec2.Client {
		cfg := aws.Config{Region: region, Credentials: creds, RetryMaxAttempts: 3}
		return ec2.NewFromConfig(cfg, func(o *ec2.Options) {
			if c.Endpoint != "" {
				o.BaseEndpoint = aws.String(c.Endpoint)
			}
		})
	}
}

type Resource struct {
	Kind          string `json:"kind"`
	Region        string `json:"region"`
	IP            string `json:"ip"`
	PrivateIP     string `json:"private_ip,omitempty"`
	PublicDNS     string `json:"public_dns,omitempty"`
	InstanceID    string `json:"instance_id,omitempty"`
	InstanceType  string `json:"instance_type,omitempty"`
	State         string `json:"state,omitempty"`
	Name          string `json:"name,omitempty"`
	AllocationID  string `json:"allocation_id,omitempty"`
	AssociationID string `json:"association_id,omitempty"`
	VpcID         string `json:"vpc_id,omitempty"`
	Private       bool   `json:"private,omitempty"`
}

func (r Resource) Running() bool {
	if r.Kind == "eip" {
		return r.AssociationID != ""
	}
	return r.State == "running"
}

func (r Resource) Title() string {
	switch r.Kind {
	case "eip":
		if r.InstanceID != "" {
			return fmt.Sprintf("AWS Elastic IP → %s", r.InstanceID)
		}
		return "AWS Elastic IP (unassociated)"
	default:
		if r.Name != "" {
			return fmt.Sprintf("AWS EC2 %s (%s)", r.Name, r.InstanceID)
		}
		return "AWS EC2 " + r.InstanceID
	}
}

func tagName(tags []types.Tag) string {
	for _, t := range tags {
		if aws.ToString(t.Key) == "Name" {
			return aws.ToString(t.Value)
		}
	}
	return ""
}

func CollectRegion(ctx context.Context, api EC2API, region string, includePrivate bool) ([]Resource, error) {
	var out []Resource

	addrs, err := api.DescribeAddresses(ctx, &ec2.DescribeAddressesInput{})
	if err != nil {
		return nil, fmt.Errorf("DescribeAddresses (%s): %w", region, err)
	}
	for _, a := range addrs.Addresses {
		ip := aws.ToString(a.PublicIp)
		if ip == "" {
			continue
		}
		r := Resource{
			Kind: "eip", Region: region, IP: ip,
			PrivateIP:     aws.ToString(a.PrivateIpAddress),
			InstanceID:    aws.ToString(a.InstanceId),
			AllocationID:  aws.ToString(a.AllocationId),
			AssociationID: aws.ToString(a.AssociationId),
			Name:          tagName(a.Tags),
		}
		out = append(out, r)
	}

	p := ec2.NewDescribeInstancesPaginator(api, &ec2.DescribeInstancesInput{})
	for p.HasMorePages() {
		page, err := p.NextPage(ctx)
		if err != nil {
			return nil, fmt.Errorf("DescribeInstances (%s): %w", region, err)
		}
		for _, res := range page.Reservations {
			for _, in := range res.Instances {
				state := ""
				if in.State != nil {
					state = string(in.State.Name)
				}
				if state == string(types.InstanceStateNameTerminated) || state == string(types.InstanceStateNameShuttingDown) {
					continue
				}
				r := Resource{
					Kind: "ec2", Region: region,
					IP:           aws.ToString(in.PublicIpAddress),
					PrivateIP:    aws.ToString(in.PrivateIpAddress),
					PublicDNS:    aws.ToString(in.PublicDnsName),
					InstanceID:   aws.ToString(in.InstanceId),
					InstanceType: string(in.InstanceType),
					State:        state,
					Name:         tagName(in.Tags),
					VpcID:        aws.ToString(in.VpcId),
				}
				if r.IP == "" {
					if !includePrivate || r.PrivateIP == "" {
						continue
					}
					r.IP, r.Private = r.PrivateIP, true
				}
				out = append(out, r)
			}
		}
	}

	ec2Idx := map[string]int{}
	for i, r := range out {
		if r.Kind == "ec2" {
			ec2Idx[r.InstanceID+"|"+r.IP] = i
		}
	}
	var dedup []Resource
	for _, r := range out {
		if r.Kind == "eip" && r.InstanceID != "" {
			if i, ok := ec2Idx[r.InstanceID+"|"+r.IP]; ok {
				out[i].AllocationID = r.AllocationID
				out[i].AssociationID = r.AssociationID
				continue
			}
		}
		dedup = append(dedup, r)
	}
	sort.SliceStable(dedup, func(i, j int) bool { return dedup[i].IP < dedup[j].IP })
	return dedup, nil
}

func ListRegions(ctx context.Context, api EC2API) ([]string, error) {
	out, err := api.DescribeRegions(ctx, &ec2.DescribeRegionsInput{})
	if err != nil {
		return nil, err
	}
	var rs []string
	for _, r := range out.Regions {
		rs = append(rs, aws.ToString(r.RegionName))
	}
	sort.Strings(rs)
	return rs, nil
}

func ParseRegions(v string) ([]string, error) {
	var out []string
	seen := map[string]bool{}
	for _, f := range strings.FieldsFunc(v, func(r rune) bool { return r == ',' || r == ' ' || r == '\n' || r == '\t' }) {
		f = strings.ToLower(strings.TrimSpace(f))
		if f == "" || seen[f] {
			continue
		}
		if !ValidRegion(f) {
			return nil, fmt.Errorf("invalid AWS region: %q", f)
		}
		seen[f] = true
		out = append(out, f)
	}
	return out, nil
}

func ValidRegion(r string) bool {
	if len(r) < 9 || len(r) > 32 {
		return false
	}
	parts := strings.Split(r, "-")
	if len(parts) < 3 {
		return false
	}
	for _, p := range parts {
		if p == "" {
			return false
		}
		for _, c := range p {
			if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9') {
				return false
			}
		}
	}
	last := parts[len(parts)-1]
	return last[0] >= '0' && last[0] <= '9'
}

func ValidateEndpoint(v string) error {
	if v == "" {
		return nil
	}
	u, err := url.Parse(v)
	if err != nil || u.Host == "" || u.User != nil {
		return fmt.Errorf("The AWS endpoint is not a valid URL")
	}
	switch u.Scheme {
	case "https":
		return nil
	case "http":
		h := u.Hostname()
		if h == "localhost" || h == "127.0.0.1" || h == "::1" || strings.HasPrefix(h, "127.") {
			return nil
		}
	}
	return fmt.Errorf("The AWS endpoint must use https (http is allowed only for localhost)")
}
