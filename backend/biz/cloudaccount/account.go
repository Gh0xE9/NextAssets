package cloudaccount

import (
	"fmt"
	"log"
	"strings"
	"unicode/utf8"

	"github.com/Gh0xE9/NextAssets/backend/biz/cloudaws"
	"github.com/Gh0xE9/NextAssets/backend/biz/node"
	"gorm.io/gorm"
)

const (
	ProviderTencent = "tencent"
	ProviderAWS     = "aws"

	MaxAccounts = 50

	encSecretID  = "cloud_account.secret_id"
	encSecretKey = "cloud_account.secret_key"

	legacyMigratedKey = "cloud.accounts_migrated"
)

type Account struct {
	ID              uint   `json:"id" gorm:"primaryKey;autoIncrement;column:id"`
	Provider        string `json:"provider" gorm:"size:32;not null;uniqueIndex:idx_cloud_acct_provider_name;column:provider"`
	Name            string `json:"name" gorm:"size:100;not null;uniqueIndex:idx_cloud_acct_provider_name;column:name"`
	SecretID        string `json:"-" gorm:"type:text;column:secret_id"`
	SecretKey       string `json:"-" gorm:"type:text;column:secret_key"`
	Region          string `json:"region" gorm:"size:64;column:region"`
	Regions         string `json:"regions" gorm:"size:512;column:regions"`
	InstanceType    string `json:"instance_type" gorm:"size:64;column:instance_type"`
	ImageID         string `json:"image_id" gorm:"size:128;column:image_id"`
	VPCID           string `json:"vpc_id" gorm:"size:128;column:vpc_id"`
	SubnetID        string `json:"subnet_id" gorm:"size:128;column:subnet_id"`
	SecurityGroupID string `json:"security_group_id" gorm:"size:128;column:security_group_id"`
	Endpoint        string `json:"endpoint" gorm:"size:512;column:endpoint"`
	Remark          string `json:"remark" gorm:"size:500;column:remark"`
	CreatedAt       int64  `json:"-" gorm:"autoCreateTime;column:created_at"`
	UpdatedAt       int64  `json:"-" gorm:"autoUpdateTime;column:updated_at"`
}

func (Account) TableName() string { return "cloud_accounts" }

type PublicAccount struct {
	ID              uint   `json:"id"`
	Provider        string `json:"provider"`
	Name            string `json:"name"`
	SecretID        string `json:"secret_id"`
	HasSecretKey    bool   `json:"has_secret_key"`
	Configured      bool   `json:"configured"`
	Region          string `json:"region"`
	Regions         string `json:"regions"`
	InstanceType    string `json:"instance_type"`
	ImageID         string `json:"image_id"`
	VPCID           string `json:"vpc_id"`
	SubnetID        string `json:"subnet_id"`
	SecurityGroupID string `json:"security_group_id"`
	Endpoint        string `json:"endpoint"`
	Remark          string `json:"remark"`
}

type Input struct {
	Provider        string
	Name            string
	SecretID        string
	SecretKey       string
	ClearSecretID   bool
	ClearSecretKey  bool
	Region          string
	Regions         string
	InstanceType    string
	ImageID         string
	VPCID           string
	SubnetID        string
	SecurityGroupID string
	Endpoint        string
	Remark          string
}

func Ensure(db *gorm.DB) error {
	if err := db.AutoMigrate(&Account{}); err != nil {
		return fmt.Errorf("failed to migrate cloud_accounts: %w", err)
	}
	return MigrateLegacy(db)
}

func (a Account) Secrets() (id, key string) {
	return node.DecryptSetting(encSecretID, a.SecretID), node.DecryptSetting(encSecretKey, a.SecretKey)
}

func (a Account) Ready() bool {
	id, key := a.Secrets()
	return strings.TrimSpace(id) != "" && strings.TrimSpace(key) != ""
}

func (a Account) Public() PublicAccount {
	id, key := a.Secrets()
	return PublicAccount{
		ID:              a.ID,
		Provider:        a.Provider,
		Name:            a.Name,
		SecretID:        node.MaskSecret(id),
		HasSecretKey:    key != "",
		Configured:      a.Ready(),
		Region:          a.Region,
		Regions:         a.Regions,
		InstanceType:    a.InstanceType,
		ImageID:         a.ImageID,
		VPCID:           a.VPCID,
		SubnetID:        a.SubnetID,
		SecurityGroupID: a.SecurityGroupID,
		Endpoint:        a.Endpoint,
		Remark:          a.Remark,
	}
}

func List(db *gorm.DB, provider string) ([]Account, error) {
	var rows []Account
	q := db.Order("id ASC")
	if provider != "" {
		q = q.Where("provider = ?", provider)
	}
	if err := q.Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func Get(db *gorm.DB, id uint) (Account, error) {
	var a Account
	if err := db.First(&a, id).Error; err != nil {
		return a, err
	}
	return a, nil
}

func GetMany(db *gorm.DB, ids []uint) ([]Account, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var rows []Account
	if err := db.Where("id IN ?", ids).Order("id ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	byID := make(map[uint]Account, len(rows))
	for _, r := range rows {
		byID[r.ID] = r
	}
	out := make([]Account, 0, len(ids))
	seen := map[uint]bool{}
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		a, ok := byID[id]
		if !ok {
			return nil, fmt.Errorf("cloud account %d was not found", id)
		}
		out = append(out, a)
	}
	return out, nil
}

func Create(db *gorm.DB, in Input) (Account, error) {
	var a Account
	if err := validateInput(in, true); err != nil {
		return a, err
	}
	var n int64
	if err := db.Model(&Account{}).Count(&n).Error; err != nil {
		return a, err
	}
	if n >= MaxAccounts {
		return a, fmt.Errorf("at most %d cloud accounts can be saved", MaxAccounts)
	}
	a, err := applyInput(Account{}, in, true)
	if err != nil {
		return a, err
	}
	if err := db.Create(&a).Error; err != nil {
		if isUniqueErr(err) {
			return a, fmt.Errorf("an account named %q already exists for %s", a.Name, displayProvider(a.Provider))
		}
		return a, err
	}
	return a, nil
}

func Update(db *gorm.DB, id uint, in Input) (Account, error) {
	var a Account
	if err := db.First(&a, id).Error; err != nil {
		return a, err
	}
	in.Provider = a.Provider
	if err := validateInput(in, false); err != nil {
		return a, err
	}
	next, err := applyInput(a, in, false)
	if err != nil {
		return a, err
	}
	if err := db.Model(&Account{}).Where("id = ?", id).Updates(map[string]any{
		"name":              next.Name,
		"secret_id":         next.SecretID,
		"secret_key":        next.SecretKey,
		"region":            next.Region,
		"regions":           next.Regions,
		"instance_type":     next.InstanceType,
		"image_id":          next.ImageID,
		"vpc_id":            next.VPCID,
		"subnet_id":         next.SubnetID,
		"security_group_id": next.SecurityGroupID,
		"endpoint":          next.Endpoint,
		"remark":            next.Remark,
	}).Error; err != nil {
		if isUniqueErr(err) {
			return a, fmt.Errorf("an account named %q already exists for %s", next.Name, displayProvider(next.Provider))
		}
		return a, err
	}
	return Get(db, id)
}

func Delete(db *gorm.DB, id uint) error {
	res := db.Delete(&Account{}, id)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func MigrateLegacy(db *gorm.DB) error {
	if node.GetSetting(db, legacyMigratedKey) == "true" {
		return nil
	}
	if err := migrateOne(db, ProviderTencent, "Default", node.GetSetting(db, "cloud.secret_id"), node.GetSetting(db, "cloud.secret_key"), Input{
		Region:          node.GetSetting(db, "cloud.region"),
		InstanceType:    node.GetSetting(db, "cloud.instance_type"),
		ImageID:         node.GetSetting(db, "cloud.image_id"),
		VPCID:           node.GetSetting(db, "cloud.vpc_id"),
		SecurityGroupID: node.GetSetting(db, "cloud.security_group_id"),
	}); err != nil {
		return err
	}
	if err := migrateOne(db, ProviderAWS, "Default", node.GetSetting(db, "aws.access_key_id"), node.GetSetting(db, "aws.secret_access_key"), Input{
		Region:       firstRegion(node.GetSetting(db, "aws.regions")),
		Regions:      node.GetSetting(db, "aws.regions"),
		Endpoint:     node.GetSetting(db, "aws.endpoint"),
		InstanceType: "t3.medium",
	}); err != nil {
		return err
	}
	return node.SaveSettings(db, map[string]string{legacyMigratedKey: "true"})
}

func migrateOne(db *gorm.DB, provider, name, secretID, secretKey string, extra Input) error {
	secretID, secretKey = strings.TrimSpace(secretID), strings.TrimSpace(secretKey)
	if secretID == "" || secretKey == "" {
		return nil
	}
	var n int64
	if err := db.Model(&Account{}).Where("provider = ?", provider).Count(&n).Error; err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	in := extra
	in.Provider = provider
	in.Name = name
	in.SecretID = secretID
	in.SecretKey = secretKey
	if _, err := Create(db, in); err != nil {
		return fmt.Errorf("failed to migrate the legacy %s account: %w", displayProvider(provider), err)
	}
	log.Printf("migrated the legacy %s credentials into a named cloud account %q", displayProvider(provider), name)
	return nil
}

func AWSConfig(a Account) (cloudaws.Config, error) {
	if a.Provider != ProviderAWS {
		return cloudaws.Config{}, fmt.Errorf("account %q is not an AWS account", a.Name)
	}
	id, key := a.Secrets()
	if id == "" || key == "" {
		return cloudaws.Config{}, fmt.Errorf("AWS credentials are missing on account %q", a.Name)
	}
	c := cloudaws.Config{AccessKeyID: id, SecretAccessKey: key, Endpoint: a.Endpoint}
	rs, err := cloudaws.ParseRegions(a.Regions)
	if err != nil {
		return c, err
	}
	if len(rs) == 0 && a.Region != "" {
		rs, err = cloudaws.ParseRegions(a.Region)
		if err != nil {
			return c, err
		}
	}
	if len(rs) == 0 {
		rs = []string{"us-east-1"}
	}
	c.Regions = rs
	return c, nil
}

func validateInput(in Input, creating bool) error {
	p := strings.ToLower(strings.TrimSpace(in.Provider))
	if p != ProviderTencent && p != ProviderAWS {
		return fmt.Errorf("provider must be tencent or aws")
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || utf8.RuneCountInString(name) > 100 {
		return fmt.Errorf("enter an account name (up to 100 characters)")
	}
	if creating && (strings.TrimSpace(in.SecretID) == "" || strings.TrimSpace(in.SecretKey) == "") {
		return fmt.Errorf("both credentials are required when adding an account")
	}
	if in.SecretID != "" && node.IsMasked(in.SecretID) {
		in.SecretID = ""
	}
	if in.SecretKey != "" && node.IsMasked(in.SecretKey) {
		in.SecretKey = ""
	}
	if p == ProviderAWS {
		if in.SecretID != "" && !cloudawsKeyID(in.SecretID) {
			return fmt.Errorf("invalid AWS access key ID")
		}
		if err := cloudaws.ValidateEndpoint(in.Endpoint); err != nil {
			return err
		}
		if strings.TrimSpace(in.Regions) != "" {
			if _, err := cloudaws.ParseRegions(in.Regions); err != nil {
				return err
			}
		}
		if strings.TrimSpace(in.Region) != "" && !cloudaws.ValidRegion(strings.ToLower(strings.TrimSpace(in.Region))) {
			return fmt.Errorf("invalid AWS region %q", in.Region)
		}
	}
	for _, field := range []struct {
		name, v string
	}{
		{"region", in.Region},
		{"instance_type", in.InstanceType},
		{"image_id", in.ImageID},
		{"vpc_id", in.VPCID},
		{"subnet_id", in.SubnetID},
		{"security_group_id", in.SecurityGroupID},
	} {
		if !cloudIDOK(field.v) {
			return fmt.Errorf("%s may only contain letters, digits, dots, underscores and hyphens", field.name)
		}
	}
	if utf8.RuneCountInString(in.Remark) > 500 {
		return fmt.Errorf("the remark must be at most 500 characters")
	}
	return nil
}

func applyInput(a Account, in Input, creating bool) (Account, error) {
	a.Provider = strings.ToLower(strings.TrimSpace(in.Provider))
	a.Name = strings.TrimSpace(in.Name)
	if creating || (strings.TrimSpace(in.SecretID) != "" && !node.IsMasked(in.SecretID)) {
		a.SecretID = node.EncryptSetting(encSecretID, strings.TrimSpace(in.SecretID))
	}
	if in.ClearSecretID {
		a.SecretID = ""
	}
	if creating || (strings.TrimSpace(in.SecretKey) != "" && !node.IsMasked(in.SecretKey)) {
		a.SecretKey = node.EncryptSetting(encSecretKey, strings.TrimSpace(in.SecretKey))
	}
	if in.ClearSecretKey {
		a.SecretKey = ""
	}
	a.Region = strings.TrimSpace(in.Region)
	a.Regions = strings.TrimSpace(in.Regions)
	a.InstanceType = strings.TrimSpace(in.InstanceType)
	a.ImageID = strings.TrimSpace(in.ImageID)
	a.VPCID = strings.TrimSpace(in.VPCID)
	a.SubnetID = strings.TrimSpace(in.SubnetID)
	a.SecurityGroupID = strings.TrimSpace(in.SecurityGroupID)
	a.Endpoint = strings.TrimSpace(in.Endpoint)
	a.Remark = strings.TrimSpace(in.Remark)
	return a, nil
}

func cloudIDOK(v string) bool {
	v = strings.TrimSpace(v)
	if len(v) > 128 {
		return false
	}
	for _, c := range v {
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '.' || c == '_' || c == '-') {
			return false
		}
	}
	return true
}

func cloudawsKeyID(v string) bool {
	if len(v) < 16 || len(v) > 128 {
		return false
	}
	for _, c := range v {
		if !(c >= 'A' && c <= 'Z' || c >= '0' && c <= '9') {
			return false
		}
	}
	return true
}

func firstRegion(v string) string {
	rs, err := cloudaws.ParseRegions(v)
	if err != nil || len(rs) == 0 {
		return "us-east-1"
	}
	return rs[0]
}

func displayProvider(p string) string {
	switch p {
	case ProviderTencent:
		return "Tencent Cloud"
	case ProviderAWS:
		return "AWS"
	default:
		return p
	}
}

func isUniqueErr(err error) bool {
	if err == nil {
		return false
	}
	s := strings.ToLower(err.Error())
	return strings.Contains(s, "unique") || strings.Contains(s, "duplicate") || strings.Contains(s, "constraint")
}
