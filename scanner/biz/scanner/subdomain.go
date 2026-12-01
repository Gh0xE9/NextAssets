package scanner

import (
	"context"
	"fmt"
	"math/rand"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Gh0xE9/NextAssets/scanner/config"
)

// SubdomainResult is one resolved candidate subdomain.
type SubdomainResult struct {
	Subdomain string
	IP        string
}

// EnumerateSubdomains brute-forces subdomains of domain with the built-in
// dictionary plus any custom words. It honours ctx for cancellation, detects
// wildcard DNS and drops candidates resolving into the wildcard set.
func EnumerateSubdomains(ctx context.Context, domain string, customWords []string, threads, max int, emit func(SubdomainResult)) ([]SubdomainResult, error) {
	domain = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(domain)), ".")
	if domain == "" || net.ParseIP(domain) != nil {
		return nil, fmt.Errorf("not a valid domain: %s", domain)
	}
	if threads <= 0 {
		threads = 100
	}
	if threads > 1000 {
		threads = 1000
	}
	words := make([]string, 0, len(config.DefaultSubdomain)+len(customWords))
	seenWord := map[string]bool{}
	for _, w := range customWords {
		w = strings.ToLower(strings.TrimSpace(w))
		if w == "" || seenWord[w] {
			continue
		}
		seenWord[w] = true
		words = append(words, w)
	}
	for _, w := range config.DefaultSubdomain {
		w = strings.ToLower(strings.TrimSpace(w))
		if w == "" || seenWord[w] {
			continue
		}
		seenWord[w] = true
		words = append(words, w)
	}
	if max > 0 && len(words) > max {
		words = words[:max]
	}

	r := &net.Resolver{}
	wildcard := wildcardIPs(ctx, r, domain)

	var (
		mu   sync.Mutex
		out  []SubdomainResult
		seen map[string]bool = map[string]bool{}
		wg   sync.WaitGroup
	)
	workers := threads
	if workers > len(words) {
		workers = len(words)
	}
	jobs := make(chan string)
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for word := range jobs {
				if ctx.Err() != nil {
					return
				}
				sub := word + "." + domain
				qctx, cancel := context.WithTimeout(ctx, 3*time.Second)
				ips, err := r.LookupHost(qctx, sub)
				cancel()
				if err != nil || len(ips) == 0 {
					continue
				}
				ip := ips[0]
				if _, bad := wildcard[ip]; bad {
					continue
				}
				mu.Lock()
				if !seen[sub] {
					seen[sub] = true
					out = append(out, SubdomainResult{Subdomain: sub, IP: ip})
				}
				mu.Unlock()
				if emit != nil {
					emit(SubdomainResult{Subdomain: sub, IP: ip})
				}
			}
		}()
	}
feed:
	for _, word := range words {
		select {
		case jobs <- word:
		case <-ctx.Done():
			break feed
		}
	}
	close(jobs)
	wg.Wait()
	return out, ctx.Err()
}

// wildcardIPs resolves two random labels; when they both answer, their IPs are
// the wildcard set every candidate would also resolve to.
func wildcardIPs(ctx context.Context, r *net.Resolver, domain string) map[string]bool {
	set := map[string]bool{}
	rnd := strconv.FormatInt(rand.Int63(), 36)
	ips1, err1 := r.LookupHost(ctx, "na-wild-"+rnd+"."+domain)
	ips2, err2 := r.LookupHost(ctx, "na-wild-"+rnd+"x."+domain)
	if err1 != nil || err2 != nil || len(ips1) == 0 || len(ips2) == 0 {
		return set
	}
	for _, ip := range append(ips1, ips2...) {
		set[ip] = true
	}
	return set
}
