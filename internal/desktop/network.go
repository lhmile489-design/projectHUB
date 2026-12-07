package desktop

import (
	"net"
	"sort"
	"strconv"
)

// LANURLs returns http URLs for non-loopback IPv4 addresses, private
// addresses first, with duplicates removed.
func LANURLs(port int, ips []net.IP) []string {
	unique := make(map[string]net.IP)
	for _, ip := range ips {
		ip4 := ip.To4()
		if ip4 == nil || ip4.IsLoopback() || ip4.IsUnspecified() || ip4.IsLinkLocalUnicast() {
			continue
		}
		unique[ip4.String()] = ip4
	}

	ordered := make([]net.IP, 0, len(unique))
	for _, ip := range unique {
		ordered = append(ordered, ip)
	}
	sort.Slice(ordered, func(i, j int) bool {
		leftPrivate := isPrivateIPv4(ordered[i])
		rightPrivate := isPrivateIPv4(ordered[j])
		if leftPrivate != rightPrivate {
			return leftPrivate
		}
		return ordered[i].String() < ordered[j].String()
	})

	urls := make([]string, 0, len(ordered))
	for _, ip := range ordered {
		urls = append(urls, "http://"+ip.String()+":"+strconv.Itoa(port)+"/")
	}
	return urls
}

func isPrivateIPv4(ip net.IP) bool {
	ip4 := ip.To4()
	if ip4 == nil {
		return false
	}
	switch {
	case ip4[0] == 10:
		return true
	case ip4[0] == 172 && ip4[1] >= 16 && ip4[1] <= 31:
		return true
	case ip4[0] == 192 && ip4[1] == 168:
		return true
	default:
		return false
	}
}

func localIPs() []net.IP {
	addresses, err := net.InterfaceAddrs()
	if err != nil {
		return nil
	}
	ips := make([]net.IP, 0, len(addresses))
	for _, address := range addresses {
		switch value := address.(type) {
		case *net.IPNet:
			ips = append(ips, value.IP)
		case *net.IPAddr:
			ips = append(ips, value.IP)
		}
	}
	return ips
}
