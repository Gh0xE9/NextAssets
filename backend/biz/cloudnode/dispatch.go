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
	Zone            string
	UserData        string
	Name            string
	HostRule        string
}

type Driver interface {
	Provision(ctx context.Context, spec Spec) (instanceID string, err error)
	Terminate(ctx context.Context, instanceIDs []string) error
	List(ctx context.Context) ([]Instance, error)
	ListHostRules(ctx context.Context) ([]HostRule, error)
	ResolveLaunch(ctx context.Context, rule string, hints Spec) (Spec, error)
}

type DriverFactory func(account cloudaccount.Account, region string) (Driver, error)

type UserDataFunc func(nodeID, token string) (string, error)

type Options struct {
	Region       string
	InstanceType string
	HostRule     string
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
	if db != nil && a.Provider == cloudaccount.ProviderAWS && a.Endpoint == "" {
		if v := node.GetSetting(db, "aws.endpoint"); v != "" {
			a.Endpoint = v
		}
	}
	region := accountRegion(a, opt)
	base.Region = region
	rule := strings.TrimSpace(opt.HostRule)
	if rule == "" {
		if c, g, ok := ParseHostRule(opt.InstanceType); ok {
			rule = FormatHostRule(c, g)
		}
	}
	if c, g, ok := ParseHostRule(rule); ok {
		rule = FormatHostRule(c, g)
	} else if rule != "" {
		return []Result{withErr(base, "invalid host rule; use a form such as 2C2G or 2g2c")}
	} else {
		return []Result{withErr(base, "select a host rule such as 2C2G")}
	}
	if opt.NewDriver == nil {
		return []Result{withErr(base, "cloud driver is not configured")}
	}
	drv, err := opt.NewDriver(a, region)
	if err != nil {
		log.Printf("cloud dispatch: account %q (%s) driver failed: %v", a.Name, a.Provider, err)
		return []Result{withErr(base, err.Error())}
	}
	spec, err := drv.ResolveLaunch(ctx, rule, ResolveHints(db, a))
	if err != nil {
		log.Printf("cloud dispatch: account %q (%s) could not resolve launch settings: %v", a.Name, a.Provider, err)
		return []Result{withErr(base, PublicError(err))}
	}
	spec.Region = region
	spec.HostRule = rule
	spec.Name = "nextassets-scanner"
	count := opt.Count
	if count < 1 {
		count = 1
	}
	var out []Result
	for i := 0; i < count; i++ {
		r := dispatchOne(ctx, db, a, spec, i, opt, drv)
		out = append(out, r)
	}
	return out
}

func dispatchOne(ctx context.Context, db *gorm.DB, a cloudaccount.Account, spec Spec, i int, opt Options, drv Driver) Result {
	r := Result{AccountID: a.ID, AccountName: a.Name, Provider: a.Provider, Region: spec.Region}
	token, tokenHash, err := node.NewNodeToken()
	if err != nil {
		return withErr(r, "failed to generate the node token")
	}
	n := node.ScannerNode{
		Name:           fmt.Sprintf("cloud-%s-%s-%d-%d", a.Provider, spec.Region, time.Now().Unix(), i+1),
		Region:         spec.Region,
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
	spec.UserData = userData
	id, err := drv.Provision(ctx, spec)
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
	low := strings.ToLower(msg)
	if strings.HasPrefix(low, "could not automatically") || strings.HasPrefix(low, "no sellable") || strings.HasPrefix(low, "no available") || strings.HasPrefix(low, "invalid host rule") || strings.HasPrefix(low, "select a host rule") {
		return msg
	}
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
