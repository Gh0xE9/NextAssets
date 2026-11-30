package scanner

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"net"
	"strings"
	"sync"

	"github.com/Gh0xE9/NextAssets/scanner/biz/model"
	"github.com/Gh0xE9/NextAssets/scanner/config"
	"github.com/Gh0xE9/NextAssets/scanner/utils"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// dbSink writes results straight into the database (standalone CLI mode).
type dbSink struct {
	db *gorm.DB
	mu sync.Mutex
}

func (s *dbSink) Asset(a model.Asset) error {
	row := model.Assets{
		IP:          a.IP,
		Hash:        a.Hash,
		Context:     sql.NullString{String: a.Context, Valid: a.Context != ""},
		Status:      int(a.Status),
		Country:     a.Country,
		CountryIcon: a.CountryIcon,
		Province:    a.Province,
		CountryEn:   a.CountryEn,
		CountryCode: a.CountryCode,
		Tags:        a.Tags,
	}
	if a.Domain != "" {
		row.Domain = sql.NullString{String: a.Domain, Valid: true}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	err := s.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "hash"}},
		DoUpdates: clause.AssignmentColumns([]string{"context", "domain", "tags", "update_time", "country", "province", "country_en", "country_code", "country_icon"}),
	}).Create(&row).Error
	if err == nil {
		fmt.Printf("[asset] %s %s\n", a.IP, shortContext(a.Context))
	}
	return err
}

func (s *dbSink) Vuln(v model.Vuln) error {
	fmt.Printf("[vuln] [%s] %s - %s\n", v.Risk, v.Name, v.Request)
	return nil
}

func (s *dbSink) Log(msg string) error {
	fmt.Println(msg)
	return nil
}

func shortContext(c string) string {
	if len(c) > 120 {
		return c[:120] + "..."
	}
	return c
}

func cliOptions(ports, tag, domain string) (Options, error) {
	if ports == "" {
		ports = config.WebPorts
	}
	pl, err := ParsePorts(ports)
	if err != nil {
		return Options{}, err
	}
	return Options{Ports: pl, Tags: tag, Domain: domain, Screenshot: ScreenshotEnabled}, nil
}

// runHosts scans hosts with `threads` hosts in parallel.
func runHosts(db *gorm.DB, jobs []hostJob, threads int, ports, tag string) {
	if threads <= 0 {
		threads = 1
	}
	sink := &dbSink{db: db}
	sem := make(chan struct{}, threads)
	var wg sync.WaitGroup
	for _, j := range jobs {
		opt, err := cliOptions(ports, tag, j.domain)
		if err != nil {
			log.Printf("invalid port parameter: %v", err)
			return
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(j hostJob, opt Options) {
			defer wg.Done()
			defer func() { <-sem }()
			r, err := ScanHost(context.Background(), sink, j.ip, opt)
			if err != nil {
				log.Printf("scan of %s failed: %v", j.ip, err)
				return
			}
			fmt.Printf("%s done: %d open ports, %d assets\n", j.ip, r.OpenPorts, r.Assets)
		}(j, opt)
	}
	wg.Wait()
}

type hostJob struct{ ip, domain string }

// ScanMultipleCIDRsConcurrent scans comma-separated IPs/CIDRs.
func ScanMultipleCIDRsConcurrent(db *gorm.DB, hosts string, threads int, ports, tag string) {
	var jobs []hostJob
	for _, h := range strings.Split(hosts, ",") {
		h = strings.TrimSpace(h)
		if h == "" {
			continue
		}
		if strings.Contains(h, "/") {
			ips, err := utils.ExpandCIDR(h)
			if err != nil {
				log.Printf("invalid CIDR %s: %v", h, err)
				continue
			}
			for _, ip := range ips {
				jobs = append(jobs, hostJob{ip: ip})
			}
			continue
		}
		if net.ParseIP(h) == nil {
			log.Printf("skipping invalid address: %s", h)
			continue
		}
		jobs = append(jobs, hostJob{ip: h})
	}
	runHosts(db, jobs, threads, ports, tag)
}

// ScanDomainsConcurrent scans already-resolved domains (domain -> IPs).
func ScanDomainsConcurrent(db *gorm.DB, m map[string][]string, threads int, ports, tag string) {
	var jobs []hostJob
	for d, ips := range m {
		for _, ip := range ips {
			jobs = append(jobs, hostJob{ip: ip, domain: d})
		}
	}
	runHosts(db, jobs, threads, ports, tag)
}

// ScanDomainsWithBruteConcurrent enumerates subdomains of the given domains
// from the built-in wordlist via DNS, then scans everything that resolves.
func ScanDomainsWithBruteConcurrent(db *gorm.DB, domains string, threads int, ports, tag string) {
	m := map[string][]string{}
	for _, d := range strings.Split(domains, ",") {
		d = strings.TrimSpace(d)
		if d == "" {
			continue
		}
		if ips, err := net.LookupHost(d); err == nil {
			m[d] = ips
		}
		found, _ := utils.BruteSubdomainsConcurrent(d, config.DefaultSubdomain, max(threads, 10))
		for sub, ip := range found {
			m[sub] = append(m[sub], ip)
		}
	}
	if len(m) == 0 {
		log.Println("no domains to scan")
		return
	}
	ScanDomainsConcurrent(db, m, threads, ports, tag)
}
