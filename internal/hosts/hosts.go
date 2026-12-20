// Package hosts distinguishes the user's own computer and network from the internet.
// Access labels rule out local file access for servers on the public internet.
// Checks omit the plain HTTP finding on the user's own network and flag a bare
// address elsewhere.
// Both use this one definition, so Tailscale and other addresses get the same
// classification in both places.
package hosts

import (
	"net/netip"
	"strconv"
	"strings"
)

// sharedSpace is 100.64.0.0/10, the carrier-grade NAT range overlay networks such as Tailscale use
// for the user's own machines (their traffic is encrypted by the overlay).
var sharedSpace = netip.MustParsePrefix("100.64.0.0/10")

// localSuffixes are the names of the local network.
var localSuffixes = []string{".localhost", ".local", ".lan", ".internal", ".home.arpa", ".localdomain"}

// overlaySuffixes are names of overlay networks that are neither surely the user's own nor surely
// public: a Tailscale name can be a machine of the user's tailnet or a Funnel name published on the
// internet. Such a host is not Local (checks treat its traffic as going online) and not Public
// (access does not rule out that it runs on this computer).
var overlaySuffixes = []string{".ts.net"}

// Local reports that a host is this computer or the user's own network: localhost, a loopback,
// private, link-local, unique-local, unspecified or shared (Tailscale) address, a bare name, or a
// name under a local suffix. An empty or templated host (`${HOST}`) is not known to be local.
func Local(host string) bool {
	host = dots.Replace(strings.ToLower(host))
	if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") && strings.Contains(host, ":") {
		host = host[1 : len(host)-1]
	}
	if host == "" || templated(host) {
		return false
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		host = strings.TrimSuffix(host, ".")
		labels := strings.Split(host, ".")
		for _, label := range labels {
			if label == "" || len(label) > 63 || strings.Trim(label, "abcdefghijklmnopqrstuvwxyz0123456789-") != "" {
				return false
			}
		}
		last := labels[len(labels)-1]
		decimal := strings.Trim(last, "0123456789") == ""
		hexadecimal := strings.HasPrefix(last, "0x") && strings.Trim(last[2:], "0123456789abcdef") == ""
		if !decimal && !hexadecimal {
			return localName(host)
		}
		ip = browserIPv4(labels)
	}
	ip = ip.Unmap()
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsUnspecified() || sharedSpace.Contains(ip)
}

var dots = strings.NewReplacer("\u3002", ".", "\uff0e", ".", "\uff61", ".")

// A browser reads the last number into all remaining octets, e.g. 127.1 is 127.0.0.1.
func browserIPv4(labels []string) netip.Addr {
	if len(labels) > 4 {
		return netip.Addr{}
	}
	var addr uint32
	for i, part := range labels {
		base := 10
		switch {
		case strings.HasPrefix(part, "0x"):
			base, part = 16, part[2:]
			if part == "" {
				part = "0"
			}
		case strings.HasPrefix(part, "0"):
			base = 8
		}
		last := i == len(labels)-1
		width := 8
		if last {
			width = 32 - 8*i
		}
		v, err := strconv.ParseUint(part, base, width)
		if err != nil {
			return netip.Addr{}
		}
		if last {
			addr |= uint32(v)
		} else {
			addr |= uint32(v) << (24 - 8*i)
		}
	}
	return netip.AddrFrom4([4]byte{byte(addr >> 24), byte(addr >> 16), byte(addr >> 8), byte(addr)})
}

func localName(host string) bool {
	if !strings.Contains(host, ".") {
		return true
	}
	for _, suffix := range localSuffixes {
		if strings.HasSuffix(host, suffix) {
			return true
		}
	}
	return false
}

// Public reports that a host is a name or an address on the internet: known (not empty, not
// templated), not Local and not an overlay network name.
func Public(host string) bool {
	h := strings.TrimSpace(host)
	return h != "" && !templated(h) && !Local(h) && !overlay(h)
}

func overlay(host string) bool {
	host = strings.TrimSuffix(dots.Replace(strings.ToLower(host)), ".")
	for _, suffix := range overlaySuffixes {
		if strings.HasSuffix(host, suffix) {
			return true
		}
	}
	return false
}

func templated(host string) bool { return strings.ContainsAny(host, "${}%<>") }
