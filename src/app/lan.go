package app

import (
	"errors"
	"net"
	"net/netip"
	"strings"
)

// A connected UDP socket selects the outgoing interface without sending a packet.
func routeIP() netip.Addr {
	c, err := net.DialUDP("udp4", nil, &net.UDPAddr{IP: net.IPv4(192, 0, 2, 1), Port: 9})
	if err != nil {
		return netip.Addr{}
	}
	defer c.Close()
	return c.LocalAddr().(*net.UDPAddr).AddrPort().Addr().Unmap()
}

func selectLAN(mode string) (netip.Prefix, error) {
	var want netip.Addr
	if mode == "auto" {
		want = routeIP()
	} else {
		ip, e := netip.ParseAddr(mode)
		if e != nil || !ip.Is4() || !ip.IsPrivate() {
			return netip.Prefix{}, errors.New("仅允许私有 IPv4 地址")
		}
		want = ip
	}
	interfaces, e := net.Interfaces()
	if e != nil {
		return netip.Prefix{}, e
	}
	var fallback netip.Prefix
	for _, nic := range interfaces {
		if nic.Flags&net.FlagUp == 0 || nic.Flags&net.FlagLoopback != 0 {
			continue
		}
		if mode == "auto" && virtualLAN(nic) {
			continue
		}
		addrs, e := nic.Addrs()
		if e != nil {
			continue
		}
		for _, a := range addrs {
			p, err := netip.ParsePrefix(a.String())
			if err != nil || !p.Addr().Is4() || !p.Addr().IsPrivate() {
				continue
			}
			if p.Addr() == want {
				return p, nil
			}
			if mode == "auto" && !fallback.IsValid() {
				fallback = p
			}
		}
	}
	if fallback.IsValid() {
		return fallback, nil
	}
	return netip.Prefix{}, errors.New("未找到匹配的内网 IPv4 地址")
}

func virtualLAN(nic net.Interface) bool {
	if nic.Flags&net.FlagPointToPoint != 0 {
		return true
	}
	name := strings.ToLower(nic.Name)
	for _, prefix := range []string{"vmware", "vethernet", "veth", "virtualbox", "docker", "br-", "virbr", "vboxnet", "vmnet", "tun", "tap", "tailscale", "wg", "zerotier"} {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return false
}
