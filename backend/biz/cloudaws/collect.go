// Package cloudaws imports AWS EC2 instances and Elastic IPs as assets.
//
// It uses the official AWS SDK for Go v2 and only calls read-only
// Describe* APIs (ec2:DescribeInstances, ec2:DescribeAddresses,
// ec2:DescribeRegions).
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

// EC2API is the subset of the EC2 client used here. *ec2.Client satisfies
// it; tests use a mock.
type EC2API interface {
	DescribeInstances(ctx context.Context, in *ec2.DescribeInstancesInput, optFns ...func(*ec2.Options)) (*ec2.DescribeInstancesOutput, error)
	DescribeAddresses(ctx context.Context, in *ec2.DescribeAddressesInput, optFns ...func(*ec2.Options)) (*ec2.DescribeAddressesOutput, error)
	DescribeRegions(ctx context.Context, in *ec2.DescribeRegionsInput, optFns ...func(*ec2.Options)) (*ec2.DescribeRegionsOutput, error)
}

// Config holds the connection settings.
type Config struct {
	AccessKeyID     string
	SecretAccessKey string
	SessionToken    string
	Regions         []string
	// Endpoint overrides the EC2 endpoint (e.g. a LocalStack URL for testing).
	Endpoint string
}

// ClientFactory builds an EC2 client for one region.
type ClientFactory func(region string) EC2API

// NewClientFactory returns a factory backed by the real SDK client. Only the
// static credentials from settings are used; environment variables and
// shared config files on the platform host are deliberately ignored.
func NewClientFactory(c Config) ClientFactory {
	creds := aws.NewCredentialsCache(credentials.NewStaticCredentialsProvider(c.AccessKeyID, c.SecretAccessKey, c.SessionToken))
	return func(region string) EC2API {
		cfg := aws.Config{Region: region, Credentials: creds, RetryMaxAttempts: 3}
		return ec2.NewFromConfig(cfg, func(o *ec2.Options) {
			if c.Endpoint != "" {
				o.BaseEndpoint = aws.String(c.Endpoint)
			}
		})
	}
}

// Resource is one discovered address.
type Resource struct {
	Kind          string `json:"kind"` // ec2 | eip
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
	Private       bool   `json:"private,omitempty"` // IP is the private address (no public IP)
}

// Running reports whether the resource should be treated as online.
func (r Resource) Running() bool {
	if r.Kind == "eip" {
		return r.AssociationID != ""
	}
	return r.State == "running"
}

// Title is a human-readable label used as the asset title.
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

// CollectRegion lists instances and Elastic IPs in one region. Instances in
// the terminated state are skipped. Instances without a public IPv4 address
// are included with their private address only when includePrivate is set.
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
	// An instance whose public IP is an Elastic IP appears twice (once as
	// eip, once as ec2); keep the richer ec2 record and drop the eip one.
	// The allocation ID is copied onto the ec2 record. Elastic IPs are
	// collected first, so ec2 records in out are updated before they are
	// appended to dedup.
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

// ListRegions returns the regions enabled for the account (used to verify
// credentials).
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

// ParseRegions splits a comma/space separated region list and validates
// each entry (e.g. us-east-1, ap-northeast-1, us-gov-west-1).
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

// ValidRegion checks the shape of a region name.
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

// ValidateEndpoint accepts an empty value, an https URL, or plain http on
// loopback (LocalStack). Credentials in the URL are rejected.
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
