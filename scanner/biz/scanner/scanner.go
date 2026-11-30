package scanner

import (
	"context"
	"net"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/Gh0xE9/NextAssets/scanner/config"
	"github.com/Gh0xE9/NextAssets/scanner/utils"

	"gorm.io/gorm"
)

// ScanSingle 扫描单个IP地址
func ScanSingle(db *gorm.DB, ip string, ports string, tag string) error {
	return ScanSingleWithDomain(db, ip, "", ports, tag)
}

// ScanSingleWithDomain 扫描单个IP地址，支持指定域名信息。
// 扫描管线（端口扫描->服务探测->GeoIP）复用 probeTarget，结果经 DBSink 写库。
func ScanSingleWithDomain(db *gorm.DB, ip string, domain string, ports string, tag string) error {
	sink := &DBSink{DB: db, Tag: tag}
	_, err := ScanSingleWithSink(sink, ip, domain, ports, tag)
	return err
}

// 新增：为单个IP扫描加超时保护，支持自定义端口
func ScanSingleWithTimeout(db *gorm.DB, ip string, timeout time.Duration, ports string, tag string) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- ScanSingle(db, ip, ports, tag)
	}()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		log.Printf("[ScanSingle] IP %s 扫描超时", ip)
		return ctx.Err()
	}
}

// 支持IP级并发池的多网段扫描
func ScanMultipleCIDRsConcurrent(db *gorm.DB, cidrs string, maxIPConcurrent int, ports string, tag string) error {
	cidrList := strings.Split(cidrs, ",")
	ipChan := make(chan string, 10000)
	var wg sync.WaitGroup

	// 统计总IP数
	totalIPs := 0
	go func() {
		for _, cidr := range cidrList {
			cidr = strings.TrimSpace(cidr)
			if cidr == "" {
				continue
			}

			// 检查是否为单个IP地址
			if net.ParseIP(cidr) != nil {
				// 是单个IP地址
				ipChan <- cidr
				totalIPs++
				log.Printf("检测到单个IP地址: %s", cidr)
			} else {
				// 尝试作为CIDR处理
				ips, err := utils.ExpandCIDR(cidr)
				if err != nil {
					log.Printf("CIDR解析失败: %s, err: %v", cidr, err)
					continue
				}
				for _, ip := range ips {
					ipChan <- ip
					totalIPs++
				}
			}
		}
		close(ipChan)
		log.Printf("所有网段展开后总IP数: %d", totalIPs)
	}()

	var scannedIPs int64 = 0
	var mu sync.Mutex

	// 消费者：并发扫描
	for i := 0; i < maxIPConcurrent; i++ {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()
			for ip := range ipChan {
				log.Printf("[Worker %d] 开始扫描IP: %s", workerID, ip)
				if err := ScanSingleWithTimeout(db, ip, 30*time.Second, ports, tag); err != nil {
					log.Printf("[Worker %d] 扫描IP %s 失败: %v", workerID, ip, err)
				}
				log.Printf("[Worker %d] 完成扫描IP: %s", workerID, ip)
				mu.Lock()
				scannedIPs++
				if scannedIPs%100 == 0 {
					log.Printf("已完成扫描IP数: %d", scannedIPs)
				}
				mu.Unlock()
			}
			log.Printf("[Worker %d] 正常退出", workerID)
		}(i)
	}
	wg.Wait()
	log.Printf("所有IP扫描完成，总计: %d", scannedIPs)
	return nil
}

// ScanDomainsConcurrent 并发扫描域名列表
func ScanDomainsConcurrent(db *gorm.DB, domainIPMap map[string][]string, maxConcurrent int, ports string, tag string) error {
	// 创建任务通道
	taskChan := make(chan struct {
		domain string
		ip     string
	}, 10000)

	var wg sync.WaitGroup

	// 统计总任务数
	totalTasks := 0
	go func() {
		for domain, ips := range domainIPMap {
			for _, ip := range ips {
				taskChan <- struct {
					domain string
					ip     string
				}{domain: domain, ip: ip}
				totalTasks++
			}
		}
		close(taskChan)
		log.Printf("域名扫描任务总数: %d", totalTasks)
	}()

	var scannedTasks int64 = 0
	var mu sync.Mutex

	// 消费者：并发扫描
	for i := 0; i < maxConcurrent; i++ {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()
			for task := range taskChan {
				log.Printf("[Worker %d] 开始扫描域名 %s -> IP: %s", workerID, task.domain, task.ip)
				if err := ScanSingleWithDomain(db, task.ip, task.domain, ports, tag); err != nil {
					log.Printf("[Worker %d] 扫描域名 %s -> IP %s 失败: %v", workerID, task.domain, task.ip, err)
				}
				log.Printf("[Worker %d] 完成扫描域名 %s -> IP: %s", workerID, task.domain, task.ip)
				mu.Lock()
				scannedTasks++
				if scannedTasks%100 == 0 {
					log.Printf("已完成扫描任务数: %d", scannedTasks)
				}
				mu.Unlock()
			}
			log.Printf("[Worker %d] 正常退出", workerID)
		}(i)
	}
	wg.Wait()
	log.Printf("所有域名扫描完成，总计: %d", scannedTasks)
	return nil
}

// ScanDomainsWithBruteConcurrent 并发扫描域名列表，支持子域名爆破
// 对每个爆破出的子域名，既通过域名访问，也通过对应的IP访问
func ScanDomainsWithBruteConcurrent(db *gorm.DB, domains string, maxConcurrent int, ports string, tag string) error {
	// 解析域名列表
	domainList := strings.Split(domains, ",")
	var allSubdomainResults = make(map[string]map[string]string) // 域名到子域名IP映射的映射

	// 获取内置子域名字典
	subDict := config.DefaultSubdomain
	log.Printf("使用内置子域名字典，共 %d 个子域名", len(subDict))

	// 对每个域名进行子域名爆破
	for _, domain := range domainList {
		domain = strings.TrimSpace(domain)
		if domain == "" {
			continue
		}

		log.Printf("开始爆破域名: %s", domain)

		// 使用并发爆破
		subdomainResults, err := utils.BruteSubdomainsConcurrent(domain, subDict, maxConcurrent)
		if err != nil {
			log.Printf("爆破域名 %s 失败: %v", domain, err)
			continue
		}

		// 保存爆破结果
		if len(subdomainResults) > 0 {
			allSubdomainResults[domain] = subdomainResults
			log.Printf("域名 %s 爆破完成，发现 %d 个子域名", domain, len(subdomainResults))
			for subdomain, ip := range subdomainResults {
				log.Printf("爆破成功: %s -> %s", subdomain, ip)
			}
		} else {
			log.Printf("域名 %s 爆破完成，未发现子域名", domain)
		}
	}

	if len(allSubdomainResults) == 0 {
		log.Printf("所有域名爆破完成，未发现任何子域名")
		return nil
	}

	// 创建任务通道，包含子域名信息和访问类型
	taskChan := make(chan struct {
		subdomain  string
		ip         string
		accessType string // "domain" 或 "ip"
	}, 10000)

	var wg sync.WaitGroup

	// 统计总任务数
	totalTasks := 0
	go func() {
		for _, subdomainResults := range allSubdomainResults {
			for subdomain, ip := range subdomainResults {
				// 添加域名访问任务
				taskChan <- struct {
					subdomain  string
					ip         string
					accessType string
				}{subdomain: subdomain, ip: ip, accessType: "domain"}
				totalTasks++

				// 添加IP访问任务
				taskChan <- struct {
					subdomain  string
					ip         string
					accessType string
				}{subdomain: subdomain, ip: ip, accessType: "ip"}
				totalTasks++
			}
		}
		close(taskChan)
		log.Printf("子域名扫描任务总数: %d (每个子域名包含域名访问和IP访问)", totalTasks)
	}()

	var scannedTasks int64 = 0
	var mu sync.Mutex

	// 消费者：并发扫描
	for i := 0; i < maxConcurrent; i++ {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()
			for task := range taskChan {
				if task.accessType == "domain" {
					// 通过域名访问
					log.Printf("[Worker %d] 开始扫描子域名(域名访问) %s -> IP: %s", workerID, task.subdomain, task.ip)
					if err := ScanSingleWithDomain(db, task.ip, task.subdomain, ports, tag); err != nil {
						log.Printf("[Worker %d] 扫描子域名(域名访问) %s -> IP %s 失败: %v", workerID, task.subdomain, task.ip, err)
					}
					log.Printf("[Worker %d] 完成扫描子域名(域名访问) %s -> IP: %s", workerID, task.subdomain, task.ip)
				} else {
					// 通过IP访问
					log.Printf("[Worker %d] 开始扫描子域名(IP访问) %s -> IP: %s", workerID, task.subdomain, task.ip)
					if err := ScanSingleWithDomain(db, task.ip, "", ports, tag); err != nil {
						log.Printf("[Worker %d] 扫描子域名(IP访问) %s -> IP %s 失败: %v", workerID, task.subdomain, task.ip, err)
					}
					log.Printf("[Worker %d] 完成扫描子域名(IP访问) %s -> IP: %s", workerID, task.subdomain, task.ip)
				}

				mu.Lock()
				scannedTasks++
				if scannedTasks%100 == 0 {
					log.Printf("已完成扫描任务数: %d", scannedTasks)
				}
				mu.Unlock()
			}
			log.Printf("[Worker %d] 正常退出", workerID)
		}(i)
	}
	wg.Wait()
	log.Printf("所有子域名扫描完成，总计: %d", scannedTasks)
	return nil
}
