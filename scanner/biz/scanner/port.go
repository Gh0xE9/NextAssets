package scanner

import (
	"fmt"
	"github.com/Gh0xE9/NextAssets/scanner/biz/model"
	"github.com/Gh0xE9/NextAssets/scanner/utils"
	"math/rand"
	"net"
	"strconv"
	"sync"
	"time"

	"github.com/google/gopacket"
	"github.com/google/gopacket/layers"
	"github.com/google/gopacket/pcap"
)

func scanPort(ip string, port int, timeout time.Duration) bool {
	address := net.JoinHostPort(ip, strconv.Itoa(port))
	conn, err := net.DialTimeout("tcp", address, timeout)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}

func scanPortsConcurrently(ip string, ports []int, timeout time.Duration, maxConcurrency int, tag string) []model.AssetDetail {
	var results []model.AssetDetail
	var mu sync.Mutex
	sem := make(chan struct{}, maxConcurrency)
	var wg sync.WaitGroup

	// 获取地理位置信息
	geo, _ := utils.GetGeoInfo(ip)
	asn, _ := utils.GetASN(ip)

	for _, port := range ports {
		wg.Add(1)
		go func(p int) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			fmt.Printf("[端口扫描] 正在扫描 %s:%d ...\n", ip, p)

			if scanPort(ip, p, timeout) {
				fmt.Printf("[端口扫描] 端口开放: %s:%d\n", ip, p)
				var service, title, icon, info string
				var jsinfo, urlinfo, secret []string
				var cert, screenshot string
				var request string

				service, title, icon, info, jsinfo, urlinfo, secret, screenshot, request = detectHTTPService(ip, p)
				if service == "" && title == "" && icon == "" && info == "" && len(jsinfo) == 0 && len(urlinfo) == 0 && len(secret) == 0 {
					service, title, icon, info, jsinfo, urlinfo, secret, cert, screenshot = detectHTTPSService(ip, p)
				}
				if service == "" && title == "" && icon == "" && info == "" && len(jsinfo) == 0 && len(urlinfo) == 0 && len(secret) == 0 {
					if ok, sshBanner := detectSSHService(ip, p, timeout); ok {
						service = "ssh"
						info = sshBanner
					}
				}

				mu.Lock()
				results = append(results, model.AssetDetail{
					IP:          ip,
					Port:        p,
					Type:        service,
					Service:     service,
					Title:       title,
					Icon:        icon,
					Info:        info,
					Finger:      "待扩展",
					JSInfo:      jsinfo,
					URL:         urlinfo,
					Request:     request,
					Response:    info,
					Cert:        cert,
					Screenshot:  screenshot,
					Secret:      secret,
					Country:     geo.Country,
					CountryIcon: geo.CountryIcon,
					Province:    geo.Province,
					CountryEn:   geo.CountryEn,
					CountryCode: geo.CountryCode,
					Asn:         asn,
				})
				mu.Unlock()
			} else {
				fmt.Printf("[端口扫描] 端口关闭: %s:%d\n", ip, p)
			}
		}(port)
	}
	wg.Wait()
	return results
}

// SYN批量端口扫描，需root权限
func SynScanPorts(ip string, ports []int, iface string, timeout time.Duration) []int {
	var openPorts []int
	localIP := getLocalIP(iface)
	if localIP == "" {
		fmt.Printf("[SYN扫描] 无法获取本地IP，网卡: %s\n", iface)
		return openPorts
	}
	srcIP := net.ParseIP(localIP)
	dstIP := net.ParseIP(ip)
	if srcIP == nil || dstIP == nil {
		fmt.Printf("[SYN扫描] IP解析失败: %s -> %s\n", localIP, ip)
		return openPorts
	}

	var wg sync.WaitGroup
	results := make(chan int, len(ports))

	for _, port := range ports {
		wg.Add(1)
		go func(p int) {
			defer wg.Done()
			// 每端口独立handle
			handle, err := pcap.OpenLive(iface, 65536, false, pcap.BlockForever)
			if err != nil {
				fmt.Printf("[SYN扫描] 打开网卡失败: %v\n", err)
				return
			}
			defer handle.Close()
			// BPF过滤器，只抓目标IP和端口的TCP包
			bpf := fmt.Sprintf("tcp and src host %s and src port %d and dst host %s", ip, p, localIP)
			handle.SetBPFFilter(bpf)

			srcPort := uint16(rand.Intn(65535-1024) + 1024)
			ipLayer := &layers.IPv4{
				SrcIP:    srcIP,
				DstIP:    dstIP,
				Protocol: layers.IPProtocolTCP,
			}
			tcpLayer := &layers.TCP{
				SrcPort: layers.TCPPort(srcPort),
				DstPort: layers.TCPPort(p),
				Seq:     rand.Uint32(),
				SYN:     true,
				Window:  14600,
			}
			tcpLayer.SetNetworkLayerForChecksum(ipLayer)
			buf := gopacket.NewSerializeBuffer()
			opts := gopacket.SerializeOptions{ComputeChecksums: true, FixLengths: true}
			gopacket.SerializeLayers(buf, opts, ipLayer, tcpLayer)

			if err := handle.WritePacketData(buf.Bytes()); err != nil {
				fmt.Printf("[SYN扫描] 发送失败: %s:%d, err: %v\n", ip, p, err)
				return
			}

			packetSource := gopacket.NewPacketSource(handle, handle.LinkType())
			t := time.After(timeout)
			for {
				select {
				case packet := <-packetSource.Packets():
					if tcpLayer := packet.Layer(layers.LayerTypeTCP); tcpLayer != nil {
						tcpResp, _ := tcpLayer.(*layers.TCP)
						if tcpResp.DstPort == layers.TCPPort(srcPort) && tcpResp.SrcPort == layers.TCPPort(p) {
							if tcpResp.SYN && tcpResp.ACK {
								results <- p
								return
							}
							if tcpResp.RST {
								return
							}
						}
					}
				case <-t:
					return
				}
			}
		}(port)
	}

	wg.Wait()
	close(results)
	for p := range results {
		openPorts = append(openPorts, p)
	}
	return openPorts
}

// 获取本地IP（指定网卡名）
func getLocalIP(iface string) string {
	i, err := net.InterfaceByName(iface)
	if err != nil {
		return ""
	}
	addrs, _ := i.Addrs()
	for _, addr := range addrs {
		if ipnet, ok := addr.(*net.IPNet); ok && !ipnet.IP.IsLoopback() && ipnet.IP.To4() != nil {
			return ipnet.IP.String()
		}
	}
	return ""
}

// 高并发批量端口扫描，带端口间隔延迟，返回开放端口列表
func ScanPorts(ip string, ports []int, timeout time.Duration, maxConcurrency int, portDelay time.Duration) []int {
	var openPorts []int
	var wg sync.WaitGroup
	sem := make(chan struct{}, maxConcurrency)
	results := make(chan int, len(ports))

	for idx, port := range ports {
		wg.Add(1)
		go func(p int, i int) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			// 端口间隔延迟
			if portDelay > 0 && i > 0 {
				time.Sleep(portDelay)
			}

			address := net.JoinHostPort(ip, strconv.Itoa(p))
			fmt.Printf("[端口扫描] 正在扫描 %s ...\n", address)
			conn, err := net.DialTimeout("tcp", address, timeout)
			if err == nil {
				conn.Close()
				fmt.Printf("[端口扫描] 端口开放: %s\n", address)
				results <- p
			} else {
				fmt.Printf("[端口扫描] 端口关闭: %s\n", address)
			}
		}(port, idx)
	}

	wg.Wait()
	close(results)
	for p := range results {
		openPorts = append(openPorts, p)
	}
	return openPorts
}
