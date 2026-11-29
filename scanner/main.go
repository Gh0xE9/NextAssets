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
	fmt.Println("NextAssets启动时间: ", time.Now().Format("2006-01-02 15:04:05"))
	fmt.Println("版本号: v0.1.0")
	fmt.Println(strings.Repeat("=", 70))
}

func main() {
	printBanner()

	// agent模式：不依赖config.yaml和MySQL，从NATS接收任务
	if len(os.Args) > 1 && os.Args[1] == "agent" {
		config.Logger = config.NewLogger(logger.Warn, "")
		config.LoadConfigTolerant("config.yaml")
		if err := agent.Run(); err != nil {
			fmt.Fprintf(os.Stderr, "agent模式启动失败: %v\n", err)
			os.Exit(1)
		}
		return
	}

	var (
		hosts      = flag.String("h", "", "要扫描的IP地址或CIDR范围，多个用逗号分隔 (例如: 10.0.0.1 或 10.0.0.0/24,10.0.0.2/24)")
		domains    = flag.String("d", "", "要扫描的域名，多个用逗号分隔 (例如: bilibili.com,www.baidu.com)")
		threads    = flag.Int("t", 1, "并发线程数 (默认: 1)")
		ports      = flag.String("p", "", "自定义端口，格式如1,2,3或1-65535，支持混合，未指定则使用内置端口")
		brute      = flag.Bool("brute", false, "启用子域名爆破功能（注意并发数量，小心DNS服务炸掉）")
		bruteShort = flag.Bool("b", false, "启用子域名爆破功能 (简写)")
		tag        = flag.String("g", "", "为扫描的资产添加标签 (例如: bilibili)")
		showHelp   = flag.Bool("help", false, "显示帮助信息")
	)

	// 解析命令行参数
	flag.Parse()

	// 显示帮助信息
	if *showHelp || flag.NFlag() == 0 {
		fmt.Println("用法: ./scanner [选项]")
		fmt.Println()
		fmt.Println("选项:")
		flag.PrintDefaults()
		fmt.Println()
		fmt.Println("示例:")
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
		fmt.Println("错误: 必须指定 -h 参数(IP/CIDR) 或 -d 参数(域名)来设置要扫描的目标")
		fmt.Println("使用 -help 查看帮助信息")
		os.Exit(1)
	}

	// 检查线程数
	if *threads <= 0 {
		fmt.Println("错误: 线程数必须大于0")
		os.Exit(1)
	}

	// 端口处理
	portStr := *ports
	if portStr == "" {
		portStr = config.WebPorts
		fmt.Println("未指定-p参数，使用内置端口:", portStr)
	} else {
		fmt.Println("自定义端口:", portStr)
	}

	config.Logger = config.NewLogger(logger.Warn, "")
	db := db.InitDB()

	// 显示标签信息
	if *tag != "" {
		fmt.Printf("使用标签: %s\n", *tag)
	}

	// 处理域名扫描
	if *domains != "" {
		// 检查是否启用子域名爆破
		enableBrute := *brute || *bruteShort

		if enableBrute {
			fmt.Printf("开始子域名爆破扫描: %s\n", *domains)
			fmt.Printf("并发线程数: %d\n", *threads)
			fmt.Println("----------------------------------------")

			// 执行子域名爆破扫描
			scanner.ScanDomainsWithBruteConcurrent(db, *domains, *threads, portStr, *tag)
		} else {
			fmt.Printf("开始扫描域名: %s\n", *domains)
			fmt.Printf("并发线程数: %d\n", *threads)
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
					fmt.Printf("警告: 无法解析域名 %s: %v\n", domain, err)
					continue
				}

				// 保存域名到IP的映射
				domainIPMap[domain] = ips
				fmt.Printf("域名 %s 解析到IP: %v\n", domain, ips)
			}

			if len(domainIPMap) == 0 {
				fmt.Println("错误: 没有解析到任何有效的IP地址")
				os.Exit(1)
			}

			// 执行域名扫描
			scanner.ScanDomainsConcurrent(db, domainIPMap, *threads, portStr, *tag)
		}
	} else {
		// 处理IP/CIDR扫描
		fmt.Printf("开始扫描 CIDR: %s\n", *hosts)
		fmt.Printf("并发线程数: %d\n", *threads)
		fmt.Println("----------------------------------------")

		// 执行扫描，传递端口参数
		scanner.ScanMultipleCIDRsConcurrent(db, *hosts, *threads, portStr, *tag)
	}

	fmt.Println("----------------------------------------")
	fmt.Println("扫描完成!")
}
