package cloudnode

import (
	"context"
	"fmt"
	"log"
	"sort"
	"strings"

	"github.com/Gh0xE9/NextAssets/backend/biz/cloudaccount"
	"github.com/Gh0xE9/NextAssets/backend/biz/node"
	"gorm.io/gorm"
)

type HostRule struct {
	AccountID    uint    `json:"account_id"`
	AccountName  string  `json:"account_name"`
	Provider     string  `json:"provider"`
	Region       string  `json:"region"`
	Rule         string  `json:"rule"`
	CPU          int     `json:"cpu"`
	MemoryGiB    float64 `json:"memory_gib"`
	InstanceType string  `json:"instance_type"`
	Family       string  `json:"family,omitempty"`
	Zone         string  `json:"zone,omitempty"`
}

type typeOffer struct {
	Type   string
	Family string
	Zone   string
	CPU    int
	Memory float64
	Score  int
}

func PickOffer(offers []typeOffer, preferType string) typeOffer {
	var best typeOffer
	found := false
	for _, o := range offers {
		if preferType != "" && strings.EqualFold(o.Type, preferType) {
			return o
		}
		if !found || o.Score < best.Score || (o.Score == best.Score && o.Type < best.Type) {
			best = o
			found = true
		}
	}
	return best
}

func GroupOffers(offers []typeOffer, preferType string) []HostRule {
	byRule := map[string][]typeOffer{}
	for _, o := range offers {
		if !SuitableHost(o.CPU, o.Memory, 0) {
			continue
		}
		r := FormatHostRule(o.CPU, o.Memory)
		byRule[r] = append(byRule[r], o)
	}
	out := make([]HostRule, 0, len(byRule))
	for rule, list := range byRule {
		best := PickOffer(list, preferType)
		out = append(out, HostRule{
			Rule:         rule,
			CPU:          best.CPU,
			MemoryGiB:    best.Memory,
			InstanceType: best.Type,
			Family:       best.Family,
			Zone:         best.Zone,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CPU != out[j].CPU {
			return out[i].CPU < out[j].CPU
		}
		return out[i].MemoryGiB < out[j].MemoryGiB
	})
	return out
}

func ListHostRules(ctx context.Context, accounts []cloudaccount.Account, opt Options) (items []HostRule, errs []AccountError) {
	for _, a := range accounts {
		if !a.Ready() {
			errs = append(errs, AccountError{AccountID: a.ID, AccountName: a.Name, Provider: a.Provider, Error: "credentials are missing on this account"})
			continue
		}
		region := accountRegion(a, opt)
		drv, err := opt.NewDriver(a, region)
		if err != nil {
			log.Printf("cloud host rules: account %q (%s) failed: %v", a.Name, a.Provider, err)
			errs = append(errs, AccountError{AccountID: a.ID, AccountName: a.Name, Provider: a.Provider, Error: PublicError(err)})
			continue
		}
		got, err := drv.ListHostRules(ctx)
		if err != nil {
			log.Printf("cloud host rules: account %q (%s) failed: %v", a.Name, a.Provider, err)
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
		items = []HostRule{}
	}
	return items, errs
}

func accountRegion(a cloudaccount.Account, opt Options) string {
	fallback := "ap-guangzhou"
	if a.Provider == cloudaccount.ProviderAWS {
		fallback = "us-east-1"
	}
	return ResolveRegion(a, opt.Region, fallback)
}

func ResolveHints(db *gorm.DB, a cloudaccount.Account) Spec {
	s := Spec{
		ImageID:         strings.TrimSpace(a.ImageID),
		VPCID:           strings.TrimSpace(a.VPCID),
		SubnetID:        strings.TrimSpace(a.SubnetID),
		SecurityGroupID: strings.TrimSpace(a.SecurityGroupID),
		InstanceType:    strings.TrimSpace(a.InstanceType),
	}
	if db == nil {
		return s
	}
	if a.Provider == cloudaccount.ProviderTencent {
		if s.ImageID == "" {
			s.ImageID = node.GetSetting(db, "cloud.image_id")
		}
		if s.VPCID == "" {
			s.VPCID = node.GetSetting(db, "cloud.vpc_id")
		}
		if s.SecurityGroupID == "" {
			s.SecurityGroupID = node.GetSetting(db, "cloud.security_group_id")
		}
		if s.InstanceType == "" {
			s.InstanceType = node.GetSetting(db, "cloud.instance_type")
		}
	}
	return s
}

func MissingLaunchError(what string) error {
	return fmt.Errorf("could not automatically resolve %s in this account and region; check that the account can list images and a default network", what)
}
