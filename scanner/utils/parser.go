package utils

import (
	"fmt"
	"net"
)

func ExpandCIDR(cidr string) ([]string, error) {
	ip, ipnet, err := net.ParseCIDR(cidr)
	if err != nil {
		return nil, err
	}
	ones, bits := ipnet.Mask.Size()
	if bits-ones > 16 { // more than 65536 addresses
		return nil, fmt.Errorf("CIDR %s is too large to expand (max /16 IPv4 or /112 IPv6); split it first", cidr)
	}
	var ips []string
	for ip := ip.Mask(ipnet.Mask); ipnet.Contains(ip); IncIP(ip) {
		ips = append(ips, ip.String())
	}
	
	if len(ips) > 2 {
		return ips[1 : len(ips)-1], nil
	}
	return ips, nil
}

func IncIP(ip net.IP) {
	for j := len(ip) - 1; j >= 0; j-- {
		ip[j]++
		if ip[j] > 0 {
			break
		}
	}
}
