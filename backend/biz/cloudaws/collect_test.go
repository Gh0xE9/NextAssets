package cloudaws

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	"github.com/aws/aws-sdk-go-v2/service/ec2/types"
)

// mockEC2 is an in-memory EC2API. No credentials or network are involved.
type mockEC2 struct {
	pages     []*ec2.DescribeInstancesOutput
	addresses []types.Address
	regions   []string
	err       error
	calls     int
}

func (m *mockEC2) DescribeInstances(_ context.Context, in *ec2.DescribeInstancesInput, _ ...func(*ec2.Options)) (*ec2.DescribeInstancesOutput, error) {
	if m.err != nil {
		return nil, m.err
	}
	i := 0
	if aws.ToString(in.NextToken) == "p0" {
		i = 1
	}
	m.calls++
	return m.pages[i], nil
}

func (m *mockEC2) DescribeAddresses(context.Context, *ec2.DescribeAddressesInput, ...func(*ec2.Options)) (*ec2.DescribeAddressesOutput, error) {
	if m.err != nil {
		return nil, m.err
	}
	return &ec2.DescribeAddressesOutput{Addresses: m.addresses}, nil
}

func (m *mockEC2) DescribeRegions(context.Context, *ec2.DescribeRegionsInput, ...func(*ec2.Options)) (*ec2.DescribeRegionsOutput, error) {
	if m.err != nil {
		return nil, m.err
	}
	out := &ec2.DescribeRegionsOutput{}
	for _, r := range m.regions {
		out.Regions = append(out.Regions, types.Region{RegionName: aws.String(r)})
	}
	return out, nil
}

func inst(id, state, pub, priv, name string) types.Instance {
	in := types.Instance{
		InstanceId:   aws.String(id),
		State:        &types.InstanceState{Name: types.InstanceStateName(state)},
		InstanceType: types.InstanceTypeT3Micro,
	}
	if pub != "" {
		in.PublicIpAddress = aws.String(pub)
	}
	if priv != "" {
		in.PrivateIpAddress = aws.String(priv)
	}
	if name != "" {
		in.Tags = []types.Tag{{Key: aws.String("Name"), Value: aws.String(name)}}
	}
	return in
}

func TestCollectRegion(t *testing.T) {
	m := &mockEC2{
		pages: []*ec2.DescribeInstancesOutput{
			{NextToken: aws.String("p0"), Reservations: []types.Reservation{{Instances: []types.Instance{
				inst("i-web", "running", "203.0.113.10", "10.0.0.10", "web"),
				inst("i-old", "terminated", "203.0.113.11", "10.0.0.11", ""),
			}}}},
			{Reservations: []types.Reservation{{Instances: []types.Instance{
				inst("i-db", "stopped", "", "10.0.0.12", "db"),
				inst("i-eip", "running", "198.51.100.20", "10.0.0.13", "api"),
			}}}},
		},
		addresses: []types.Address{
			{PublicIp: aws.String("198.51.100.20"), AllocationId: aws.String("eipalloc-1"), AssociationId: aws.String("eipassoc-1"), InstanceId: aws.String("i-eip")},
			{PublicIp: aws.String("198.51.100.21"), AllocationId: aws.String("eipalloc-2")},
		},
	}
	got, err := CollectRegion(context.Background(), m, "us-east-1", false)
	if err != nil {
		t.Fatal(err)
	}
	if m.calls != 2 {
		t.Fatalf("expected 2 DescribeInstances pages, got %d", m.calls)
	}
	ips := map[string]Resource{}
	for _, r := range got {
		ips[r.IP] = r
	}
	if len(got) != 3 {
		t.Fatalf("expected 3 resources (web, api via EIP, unassociated EIP), got %d: %+v", len(got), got)
	}
	if r := ips["203.0.113.10"]; r.Kind != "ec2" || r.Name != "web" || !r.Running() {
		t.Errorf("web instance: %+v", r)
	}
	if r := ips["198.51.100.20"]; r.Kind != "ec2" || r.AllocationID != "eipalloc-1" || r.InstanceID != "i-eip" {
		t.Errorf("EIP-backed instance should be merged into the ec2 record: %+v", r)
	}
	if r := ips["198.51.100.21"]; r.Kind != "eip" || r.Running() || r.Title() != "AWS Elastic IP (unassociated)" {
		t.Errorf("unassociated EIP: %+v", r)
	}
	if _, ok := ips["203.0.113.11"]; ok {
		t.Error("terminated instance must be skipped")
	}

	// with private addresses
	m.calls = 0
	got, _ = CollectRegion(context.Background(), m, "us-east-1", true)
	found := false
	for _, r := range got {
		if r.InstanceID == "i-db" {
			found = r.Private && r.IP == "10.0.0.12" && !r.Running()
		}
	}
	if !found {
		t.Errorf("stopped instance without public IP should be included with its private IP: %+v", got)
	}
}

func TestCollectRegionError(t *testing.T) {
	m := &mockEC2{err: errors.New("UnauthorizedOperation")}
	if _, err := CollectRegion(context.Background(), m, "eu-west-1", false); err == nil || !strings.Contains(err.Error(), "eu-west-1") {
		t.Fatalf("expected region-tagged error, got %v", err)
	}
}

func TestListRegions(t *testing.T) {
	rs, err := ListRegions(context.Background(), &mockEC2{regions: []string{"us-west-2", "ap-northeast-1"}})
	if err != nil || strings.Join(rs, ",") != "ap-northeast-1,us-west-2" {
		t.Fatalf("got %v %v", rs, err)
	}
}

func TestParseRegions(t *testing.T) {
	rs, err := ParseRegions(" us-east-1, ap-northeast-1 us-east-1,us-gov-west-1")
	if err != nil || strings.Join(rs, ",") != "us-east-1,ap-northeast-1,us-gov-west-1" {
		t.Fatalf("got %v %v", rs, err)
	}
	for _, bad := range []string{"us-east", "US_EAST_1", "us-east-1;rm", "../x-y-1"} {
		if _, err := ParseRegions(bad); err == nil {
			t.Errorf("%q should be rejected", bad)
		}
	}
}

func TestValidateEndpoint(t *testing.T) {
	for _, ok := range []string{"", "https://ec2.us-east-1.amazonaws.com", "http://127.0.0.1:4566", "http://localhost:4566"} {
		if err := ValidateEndpoint(ok); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
	for _, bad := range []string{"http://10.0.0.1:4566", "https://user:pw@example.com", "ftp://x", "not a url"} {
		if err := ValidateEndpoint(bad); err == nil {
			t.Errorf("%q should be rejected", bad)
		}
	}
}

// TestSDKClientAgainstFakeEndpoint drives the real SDK v2 client (signing,
// query protocol, XML decoding, pagination) against a local fake EC2
// endpoint. The credentials are dummies and nothing leaves 127.0.0.1.
func TestSDKClientAgainstFakeEndpoint(t *testing.T) {
	const keyID = "AKIDTESTONLY00000000"
	var actions []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.Header.Get("Authorization"), "Credential="+keyID+"/") || !strings.Contains(r.Header.Get("Authorization"), "/ap-northeast-1/ec2/aws4_request") {
			http.Error(w, "bad signature", http.StatusForbidden)
			return
		}
		body, _ := io.ReadAll(r.Body)
		q, _ := url.ParseQuery(string(body))
		actions = append(actions, q.Get("Action"))
		w.Header().Set("Content-Type", "text/xml")
		switch q.Get("Action") {
		case "DescribeAddresses":
			io.WriteString(w, `<DescribeAddressesResponse xmlns="http://ec2.amazonaws.com/doc/2016-11-15/"><requestId>1</requestId><addressesSet><item><publicIp>198.51.100.7</publicIp><allocationId>eipalloc-7</allocationId><domain>vpc</domain></item></addressesSet></DescribeAddressesResponse>`)
		case "DescribeInstances":
			if q.Get("NextToken") == "" {
				io.WriteString(w, `<DescribeInstancesResponse xmlns="http://ec2.amazonaws.com/doc/2016-11-15/"><requestId>2</requestId><reservationSet><item><reservationId>r-1</reservationId><instancesSet><item><instanceId>i-0abc</instanceId><instanceState><code>16</code><name>running</name></instanceState><privateIpAddress>10.1.0.5</privateIpAddress><ipAddress>203.0.113.5</ipAddress><dnsName>ec2-203-0-113-5.compute.example</dnsName><instanceType>t3.small</instanceType><tagSet><item><key>Name</key><value>portal</value></item></tagSet></item></instancesSet></item></reservationSet><nextToken>tok2</nextToken></DescribeInstancesResponse>`)
			} else {
				io.WriteString(w, `<DescribeInstancesResponse xmlns="http://ec2.amazonaws.com/doc/2016-11-15/"><requestId>3</requestId><reservationSet><item><reservationId>r-2</reservationId><instancesSet><item><instanceId>i-0def</instanceId><instanceState><code>80</code><name>stopped</name></instanceState><privateIpAddress>10.1.0.6</privateIpAddress><instanceType>t3.small</instanceType></item></instancesSet></item></reservationSet></DescribeInstancesResponse>`)
			}
		case "DescribeRegions":
			io.WriteString(w, `<DescribeRegionsResponse xmlns="http://ec2.amazonaws.com/doc/2016-11-15/"><requestId>4</requestId><regionInfo><item><regionName>ap-northeast-1</regionName><regionEndpoint>ec2.ap-northeast-1.amazonaws.com</regionEndpoint></item></regionInfo></DescribeRegionsResponse>`)
		default:
			http.Error(w, "unexpected action", http.StatusBadRequest)
		}
	}))
	defer srv.Close()

	f := NewClientFactory(Config{AccessKeyID: keyID, SecretAccessKey: "dummy-secret-for-tests", Endpoint: srv.URL})
	cli := f("ap-northeast-1")
	rs, err := ListRegions(context.Background(), cli)
	if err != nil || len(rs) != 1 || rs[0] != "ap-northeast-1" {
		t.Fatalf("ListRegions: %v %v", rs, err)
	}
	got, err := CollectRegion(context.Background(), cli, "ap-northeast-1", true)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("expected 3 resources, got %+v", got)
	}
	byIP := map[string]Resource{}
	for _, r := range got {
		byIP[r.IP] = r
	}
	if r := byIP["203.0.113.5"]; r.Name != "portal" || r.PublicDNS == "" || r.InstanceType != "t3.small" || !r.Running() {
		t.Errorf("portal: %+v", r)
	}
	if r := byIP["10.1.0.6"]; !r.Private || r.State != "stopped" {
		t.Errorf("stopped private instance: %+v", r)
	}
	if r := byIP["198.51.100.7"]; r.Kind != "eip" || r.AllocationID != "eipalloc-7" {
		t.Errorf("eip: %+v", r)
	}
	if strings.Join(actions, ",") != "DescribeRegions,DescribeAddresses,DescribeInstances,DescribeInstances" {
		t.Errorf("unexpected call sequence: %v", actions)
	}
}
