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
