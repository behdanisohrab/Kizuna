package dnsserver

import "net"

func netParseIPv4(s string) net.IP {
	ip := net.ParseIP(s)
	if ip == nil {
		return nil
	}
	return ip.To4()
}

func netParseIP(s string) net.IP {
	return net.ParseIP(s)
}
