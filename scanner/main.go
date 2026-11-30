package main

import (
	"flag"
	"fmt"
	"github.com/Gh0xE9/NextAssets/scanner/agent"
	"github.com/Gh0xE9/NextAssets/scanner/biz/scanner"
	"github.com/Gh0xE9/NextAssets/scanner/config"
	"github.com/Gh0xE9/NextAssets/scanner/db"
	"net"
	"os"
	"strings"
	"time"

	"gorm.io/gorm/logger"
)

func printBanner() {
	banner := `
__   _ _______ _     _ _______ _______ _______ _______ _______ _______ _______
| \  | |______  \___/     |    |_____| |______ |______ |______    |    |______
|  \_| |______ _/   \_    |    |     | ______| ______| |______    |    ______|
`
	fmt.Println(banner)
	fmt.Println("NextAssets started at: ", time.Now().Format("2006-01-02 15:04:05"))
	fmt.Println("Version: v0.1.0")
	fmt.Println(strings.Repeat("=", 70))
}

func main() {
	printBanner()

	// agent模式：不依赖config.yaml和MySQL，从NATS接收任务
	if len(os.Args) > 1 && os.Args[1] == "agent" {
		config.Logger = config.NewLogger(logger.Warn, "")
		config.LoadConfigTolerant("config.yaml")
		if err := agent.Run(); err != nil {
			fmt.Fprintf(os.Stderr, "agent mode failed to start: %v\n", err)
			os.Exit(1)
		}
		return
	}

	var (
		hosts      = flag.String("h", "", "IP addresses or CIDR ranges to scan, comma-separated (e.g. 10.0.0.1 or 10.0.0.0/24,10.0.0.2/24)")
		domains    = flag.String("d", "", "Domains to scan, comma-separated (e.g. example.com,www.example.org)")
		threads    = flag.Int("t", 1, "Concurrency (default: 1)")
		ports      = flag.String("p", "", "Custom ports such as 1,2,3 or 1-65535 (mixed allowed); built-in ports are used if omitted")
		brute      = flag.Bool("brute", false, "Enable subdomain enumeration (mind the concurrency to avoid overloading DNS)")
		bruteShort = flag.Bool("b", false, "Enable subdomain enumeration (short form)")
		tag        = flag.String("g", "", "Tag to add to scanned assets (e.g. demo)")
		showHelp   = flag.Bool("help", false, "Show help")
	)

	// 解析命令行参数
	flag.Parse()

	// 显示帮助信息
	if *showHelp || flag.NFlag() == 0 {
		fmt.Println("Usage: ./scanner [options]")
		fmt.Println()
		fmt.Println("Options:")
		flag.PrintDefaults()
		fmt.Println()
		fmt.Println("Examples:")
		fmt.Println("  ./scanner -h 10.0.0.1")
		fmt.Println("  ./scanner -h 10.0.0.0/24")
		fmt.Println("  ./scanner -h 10.0.0.0/24,10.0.0.2/24")
		fmt.Println("  ./scanner -d bilibili.com,www.baidu.com")
		fmt.Println("  ./scanner -h 10.0.0.1 -t 10")
		fmt.Println("  ./scanner -h 10.0.0.0/24 -p 80,443,8080")
		fmt.Println("  ./scanner -h 10.0.0.0/24 -p 1-65535 -t 64")
		fmt.Println("  ./scanner -d bilibili.com -p 80,443,8080 -t 10")
		fmt.Println("  ./scanner -d bilibili.com --brute -t 10")
		fmt.Println("  ./scanner -d bilibili.com -b -p 80,443,8080 -t 10")
		fmt.Println("  ./scanner -h 10.0.0.1 -g bilibili")
		fmt.Println("  ./scanner -d bilibili.com -g company")
		fmt.Println("  ./scanner -help")
		os.Exit(0)
	}

	// 检查必需参数
	if *hosts == "" && *domains == "" {
		fmt.Println("Error: specify targets with -h (IP/CIDR) or -d (domains)")
		fmt.Println("Run with -help for usage")
		os.Exit(1)
	}

	// 检查线程数
	if *threads <= 0 {
		fmt.Println("Error: the thread count must be greater than 0")
		os.Exit(1)
	}

	// 端口处理
	portStr := *ports
	if portStr == "" {
		portStr = config.WebPorts
		fmt.Println("No -p given; using built-in ports:", portStr)
	} else {
		fmt.Println("Custom ports:", portStr)
	}

	config.Logger = config.NewLogger(logger.Warn, "")
	db := db.InitDB()

	// 显示标签信息
	if *tag != "" {
		fmt.Printf("Using tag: %s\n", *tag)
	}

	// 处理域名扫描
	if *domains != "" {
		// 检查是否启用子域名爆破
		enableBrute := *brute || *bruteShort

		if enableBrute {
			fmt.Printf("Starting subdomain enumeration: %s\n", *domains)
			fmt.Printf("Concurrency: %d\n", *threads)
			fmt.Println("----------------------------------------")

			// 执行子域名爆破扫描
			scanner.ScanDomainsWithBruteConcurrent(db, *domains, *threads, portStr, *tag)
		} else {
			fmt.Printf("Scanning domain: %s\n", *domains)
			fmt.Printf("Concurrency: %d\n", *threads)
			fmt.Println("----------------------------------------")

			// 解析域名并获取IP列表
			domainList := strings.Split(*domains, ",")
			var domainIPMap = make(map[string][]string) // 域名到IP的映射

			for _, domain := range domainList {
				domain = strings.TrimSpace(domain)
				if domain == "" {
					continue
				}

				// 解析域名获取IP
				ips, err := net.LookupHost(domain)
				if err != nil {
					fmt.Printf("Warning: cannot resolve domain %s: %v\n", domain, err)
					continue
				}

				// 保存域名到IP的映射
				domainIPMap[domain] = ips
				fmt.Printf("Domain %s resolved to: %v\n", domain, ips)
			}

			if len(domainIPMap) == 0 {
				fmt.Println("Error: no valid IP address resolved")
				os.Exit(1)
			}

			// 执行域名扫描
			scanner.ScanDomainsConcurrent(db, domainIPMap, *threads, portStr, *tag)
		}
	} else {
		// 处理IP/CIDR扫描
		fmt.Printf("Scanning CIDR: %s\n", *hosts)
		fmt.Printf("Concurrency: %d\n", *threads)
		fmt.Println("----------------------------------------")

		// 执行扫描，传递端口参数
		scanner.ScanMultipleCIDRsConcurrent(db, *hosts, *threads, portStr, *tag)
	}

	fmt.Println("----------------------------------------")
	fmt.Println("Scan complete.")
}
