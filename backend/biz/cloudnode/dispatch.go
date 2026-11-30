package cloudnode

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/Gh0xE9/NextAssets/backend/biz/cloudaccount"
	"github.com/Gh0xE9/NextAssets/backend/biz/cloudaws"
	"github.com/Gh0xE9/NextAssets/backend/biz/node"
	"gorm.io/gorm"
)

type Instance struct {
	AccountID     uint   `json:"account_id"`
	AccountName   string `json:"account_name"`
	Provider      string `json:"provider"`
	InstanceID    string `json:"instance_id"`
	InstanceName  string `json:"instance_name"`
	InstanceType  string `json:"instance_type"`
	InstanceState string `json:"instance_state"`
	PrivateIP     string `json:"private_ip"`
	PublicIP      string `json:"public_ip"`
	Region        string `json:"region"`
	CreatedTime   string `json:"created_time"`
}

type AccountError struct {
	AccountID   uint   `json:"account_id"`
	AccountName string `json:"account_name"`
	Provider    string `json:"provider"`
	Error       string `json:"error"`
}

type Result struct {
	AccountID   uint   `json:"account_id"`
	AccountName string `json:"account_name"`
	Provider    string `json:"provider"`
	Region      string `json:"region"`
	NodeID      uint   `json:"node_id,omitempty"`
	Token       string `json:"token,omitempty"`
	InstanceID  string `json:"instance_id,omitempty"`
	Error       string `json:"error,omitempty"`
}

type Spec struct {
	Region          string
	InstanceType    string
	ImageID         string
	VPCID           string
	SubnetID        string
	SecurityGroupID string
	UserData        string
	Name            string
}

type Driver interface {
	Provision(ctx context.Context, spec Spec) (instanceID string, err error)
	Terminate(ctx context.Context, instanceIDs []string) error
	List(ctx context.Context) ([]Instance, error)
}

type DriverFactory func(account cloudaccount.Account, region string) (Driver, error)

type UserDataFunc func(nodeID, token string) (string, error)

type Options struct {
	Region       string
	InstanceType string
	Count        int
	NewDriver    DriverFactory
	UserData     UserDataFunc
}

func ResolveRegion(a cloudaccount.Account, override, fallback string) string {
	if strings.TrimSpace(override) != "" {
		return strings.TrimSpace(override)
	}
	if strings.TrimSpace(a.Region) != "" {
		return strings.TrimSpace(a.Region)
	}
	return strings.TrimSpace(fallback)
}

func ResolveInstanceType(a cloudaccount.Account, override, fallback string) string {
	if strings.TrimSpace(override) != "" {
		return strings.TrimSpace(override)
	}
	if strings.TrimSpace(a.InstanceType) != "" {
		return strings.TrimSpace(a.InstanceType)
	}
	return strings.TrimSpace(fallback)
}

func ResolveImage(a cloudaccount.Account, fallback string) string {
	if strings.TrimSpace(a.ImageID) != "" {
		return strings.TrimSpace(a.ImageID)
	}
	return strings.TrimSpace(fallback)
}

func Dispatch(ctx context.Context, db *gorm.DB, accounts []cloudaccount.Account, opt Options) []Result {
	out := make([]Result, 0, len(accounts)*max(opt.Count, 1))
	for _, a := range accounts {
		res := dispatchAccount(ctx, db, a, opt)
		out = append(out, res...)
	}
	return out
}

func dispatchAccount(ctx context.Context, db *gorm.DB, a cloudaccount.Account, opt Options) []Result {
	base := Result{AccountID: a.ID, AccountName: a.Name, Provider: a.Provider}
	if !a.Ready() {
		log.Printf("cloud dispatch: account %q (%s) has no credentials", a.Name, a.Provider)
		return []Result{withErr(base, "credentials are missing on this account")}
	}
	fallbackRegion := "ap-guangzhou"
	fallbackType := "S5.MEDIUM4"
	fallbackImage := ""
	if a.Provider == cloudaccount.ProviderAWS {
		fallbackRegion = "us-east-1"
		fallbackType = "t3.medium"
	}
	if db != nil {
		if a.Provider == cloudaccount.ProviderTencent {
			if v := node.GetSetting(db, "cloud.region"); v != "" {
				fallbackRegion = v
			}
			if v := node.GetSetting(db, "cloud.instance_type"); v != "" {
				fallbackType = v
			}
			fallbackImage = node.GetSetting(db, "cloud.image_id")
		} else if a.Provider == cloudaccount.ProviderAWS {
			if v := node.GetSetting(db, "aws.endpoint"); v != "" && a.Endpoint == "" {
				a.Endpoint = v
			}
		}
	}
	region := ResolveRegion(a, opt.Region, fallbackRegion)
	itype := ResolveInstanceType(a, opt.InstanceType, fallbackType)
	image := ResolveImage(a, fallbackImage)
	base.Region = region
	if a.Provider == cloudaccount.ProviderAWS && image == "" {
		log.Printf("cloud dispatch: account %q (AWS) has no AMI / image_id", a.Name)
		return []Result{withErr(base, "set an AMI ID (image_id) on this AWS account before dispatching nodes")}
	}
	if opt.NewDriver == nil {
		return []Result{withErr(base, "cloud driver is not configured")}
	}
	drv, err := opt.NewDriver(a, region)
	if err != nil {
		log.Printf("cloud dispatch: account %q (%s) driver failed: %v", a.Name, a.Provider, err)
		return []Result{withErr(base, err.Error())}
	}
	vpc, subnet, sg := a.VPCID, a.SubnetID, a.SecurityGroupID
	if db != nil && a.Provider == cloudaccount.ProviderTencent {
		if vpc == "" {
			vpc = node.GetSetting(db, "cloud.vpc_id")
		}
		if sg == "" {
			sg = node.GetSetting(db, "cloud.security_group_id")
		}
	}
	count := opt.Count
	if count < 1 {
		count = 1
	}
	var out []Result
	for i := 0; i < count; i++ {
		r := dispatchOne(ctx, db, a, region, itype, image, vpc, subnet, sg, i, opt, drv)
		out = append(out, r)
	}
	return out
}

func dispatchOne(ctx context.Context, db *gorm.DB, a cloudaccount.Account, region, itype, image, vpc, subnet, sg string, i int, opt Options, drv Driver) Result {
	r := Result{AccountID: a.ID, AccountName: a.Name, Provider: a.Provider, Region: region}
	token, tokenHash, err := node.NewNodeToken()
	if err != nil {
		return withErr(r, "failed to generate the node token")
	}
	n := node.ScannerNode{
		Name:           fmt.Sprintf("cloud-%s-%s-%d-%d", a.Provider, region, time.Now().Unix(), i+1),
		Region:         region,
		Token:          tokenHash,
		Status:         "unknown",
		CloudAccountID: a.ID,
		CloudProvider:  a.Provider,
	}
	if err := db.Create(&n).Error; err != nil {
		log.Printf("cloud dispatch: account %q failed to create the node record: %v", a.Name, err)
		return withErr(r, "failed to create the node record")
	}
	userData, err := opt.UserData(fmt.Sprintf("%d", n.ID), token)
	if err != nil {
		db.Delete(&node.ScannerNode{}, n.ID)
		return withErr(r, err.Error())
	}
	id, err := drv.Provision(ctx, Spec{
		Region:          region,
		InstanceType:    itype,
		ImageID:         image,
		VPCID:           vpc,
		SubnetID:        subnet,
		SecurityGroupID: sg,
		UserData:        userData,
		Name:            "nextassets-scanner",
	})
	if err != nil {
		db.Delete(&node.ScannerNode{}, n.ID)
		log.Printf("cloud dispatch: account %q (%s) provision failed: %v", a.Name, a.Provider, err)
		return withErr(r, PublicError(err))
	}
	if id != "" {
		_ = db.Model(&node.ScannerNode{}).Where("id = ?", n.ID).Update("instance_id", id).Error
	}
	r.NodeID = n.ID
	r.Token = token
	r.InstanceID = id
	return r
}

func ListInstances(ctx context.Context, accounts []cloudaccount.Account, opt Options) (items []Instance, errs []AccountError) {
	for _, a := range accounts {
		if !a.Ready() {
			errs = append(errs, AccountError{AccountID: a.ID, AccountName: a.Name, Provider: a.Provider, Error: "credentials are missing on this account"})
			continue
		}
		fallback := "ap-guangzhou"
		if a.Provider == cloudaccount.ProviderAWS {
			fallback = "us-east-1"
		}
		region := ResolveRegion(a, opt.Region, fallback)
		drv, err := opt.NewDriver(a, region)
		if err != nil {
			log.Printf("cloud list: account %q (%s) failed: %v", a.Name, a.Provider, err)
			errs = append(errs, AccountError{AccountID: a.ID, AccountName: a.Name, Provider: a.Provider, Error: PublicError(err)})
			continue
		}
		got, err := drv.List(ctx)
		if err != nil {
			log.Printf("cloud list: account %q (%s) failed: %v", a.Name, a.Provider, err)
			errs = append(errs, AccountError{AccountID: a.ID, AccountName: a.Name, Provider: a.Provider, Error: PublicError(err)})
			continue
		}
		for i := range got {
			got[i].AccountID = a.ID
			got[i].AccountName = a.Name
			got[i].Provider = a.Provider
			if got[i].Region == "" {
				got[i].Region = region
			}
		}
		items = append(items, got...)
	}
	if items == nil {
		items = []Instance{}
	}
	return items, errs
}

func Terminate(ctx context.Context, accounts map[uint]cloudaccount.Account, items []Instance, opt Options) []AccountError {
	grouped := map[uint]map[string][]string{}
	var errs []AccountError
	for _, it := range items {
		a, ok := accounts[it.AccountID]
		if !ok {
			errs = append(errs, AccountError{AccountID: it.AccountID, Error: "cloud account was not found"})
			continue
		}
		region := it.Region
		if region == "" {
			fallback := "ap-guangzhou"
			if a.Provider == cloudaccount.ProviderAWS {
				fallback = "us-east-1"
			}
			region = ResolveRegion(a, opt.Region, fallback)
		}
		if grouped[a.ID] == nil {
			grouped[a.ID] = map[string][]string{}
		}
		grouped[a.ID][region] = append(grouped[a.ID][region], it.InstanceID)
	}
	for id, byRegion := range grouped {
		a := accounts[id]
		for region, ids := range byRegion {
			drv, err := opt.NewDriver(a, region)
			if err != nil {
				log.Printf("cloud terminate: account %q (%s) failed: %v", a.Name, a.Provider, err)
				errs = append(errs, AccountError{AccountID: a.ID, AccountName: a.Name, Provider: a.Provider, Error: PublicError(err)})
				continue
			}
			if err := drv.Terminate(ctx, ids); err != nil {
				log.Printf("cloud terminate: account %q (%s) failed: %v", a.Name, a.Provider, err)
				errs = append(errs, AccountError{AccountID: a.ID, AccountName: a.Name, Provider: a.Provider, Error: PublicError(err)})
			}
		}
	}
	return errs
}

func PublicError(err error) string {
	if err == nil {
		return "Cloud API call failed"
	}
	msg := err.Error()
	if i := strings.Index(msg, "Code="); i >= 0 {
		code := msg[i+5:]
		if j := strings.IndexAny(code, ", "); j >= 0 {
			code = code[:j]
		}
		return "Cloud API call failed: " + code
	}
	if strings.Contains(strings.ToLower(msg), "unauthorized") || strings.Contains(msg, "AuthFailure") || strings.Contains(msg, "InvalidClientTokenId") || strings.Contains(msg, "SignatureDoesNotMatch") {
		return "Cloud API authentication failed"
	}
	if len(msg) > 240 {
		msg = msg[:240]
	}
	return "Cloud API call failed: " + msg
}

func DefaultDriverFactory() DriverFactory {
	return func(account cloudaccount.Account, region string) (Driver, error) {
		switch account.Provider {
		case cloudaccount.ProviderTencent:
			id, key := account.Secrets()
			return NewTencentDriver(id, key, region)
		case cloudaccount.ProviderAWS:
			cfg, err := cloudaccount.AWSConfig(account)
			if err != nil {
				return nil, err
			}
			return NewAWSDriver(cfg, region), nil
		default:
			return nil, fmt.Errorf("unsupported cloud provider %q", account.Provider)
		}
	}
}

func withErr(r Result, msg string) Result {
	r.Error = msg
	return r
}

func AWSConfigFromAccount(a cloudaccount.Account, fallbackEndpoint string) (cloudaws.Config, error) {
	cfg, err := cloudaccount.AWSConfig(a)
	if err != nil {
		return cfg, err
	}
	if cfg.Endpoint == "" {
		cfg.Endpoint = fallbackEndpoint
	}
	return cfg, nil
}
