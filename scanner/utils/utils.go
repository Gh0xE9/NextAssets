package utils

import (
	"crypto/md5"
	"encoding/hex"
	"net"
	"sync"
)

func GenerateHash(ip string) string {
	h := md5.New()
	h.Write([]byte(ip))
	return hex.EncodeToString(h.Sum(nil))
}

// ResolveDomainToIP 解析域名为第一个A记录IP
func ResolveDomainToIP(domain string) (string, error) {
	ips, err := net.LookupHost(domain)
	if err != nil || len(ips) == 0 {
		return "", err
	}
	return ips[0], nil
}

// BruteSubdomains 爆破子域名并返回可解析的子域名及其IP，并打印爆破成功的数据
func BruteSubdomains(domain string, subDict []string) (map[string]string, error) {
	result := make(map[string]string)
	for _, sub := range subDict {
		subdomain := sub + "." + domain
		ips, err := net.LookupHost(subdomain)
		if err == nil && len(ips) > 0 {
			result[subdomain] = ips[0]
			// 打印爆破成功的数据
			println("Credential check succeeded:", subdomain, "->", ips[0])
		}
	}
	return result, nil
}

// BruteSubdomainsConcurrent 并发爆破子域名，concurrency为最大并发数，实时输出爆破进度
func BruteSubdomainsConcurrent(domain string, subDict []string, concurrency int) (map[string]string, error) {
	result := make(map[string]string)
	var mu sync.Mutex
	wg := sync.WaitGroup{}
	sem := make(chan struct{}, concurrency)
	for _, sub := range subDict {
		wg.Add(1)
		sem <- struct{}{} // 占用一个并发槽
		go func(sub string) {
			defer wg.Done()
			subdomain := sub + "." + domain
			ips, err := net.LookupHost(subdomain)
			if err == nil && len(ips) > 0 {
				mu.Lock()
				result[subdomain] = ips[0]
				mu.Unlock()
				println("Credential check succeeded:", subdomain, "->", ips[0])
			} else {
				println("Credential check failed:", subdomain)
			}
			<-sem // 释放并发槽
		}(sub)
	}
	wg.Wait()
	return result, nil
}
