package networkingsuite

import (
	"fmt"
	"net/netip"
	"strings"

	"github.com/sacloud/sacloud-sdk-go/srn"
)

// The address rules below are the ones the manual publishes under "仕様":
// https://manual.sakura.ad.jp/cloud/network/networking-suite/about.html

// Bounds of the prefix length of a subnet group's and a subnet's range.
const (
	minPrefixBits = 16
	maxPrefixBits = 28
)

// Addresses the system reserves in every subnet: the first four and the last.
const (
	reservedHead = 4
	reservedTail = 1
)

// subnetGroupRanges are the ranges a subnet group's range must lie within.
var subnetGroupRanges = []netip.Prefix{
	netip.MustParsePrefix("10.0.0.0/8"),
	netip.MustParsePrefix("172.16.0.0/12"),
	netip.MustParsePrefix("192.168.0.0/16"),
	netip.MustParsePrefix("100.64.0.0/10"),
}

// parseRange parses an IPv4 range in CIDR form with a prefix length the
// service accepts. The address must be the range's network address.
func parseRange(cidr string) (netip.Prefix, error) {
	p, err := netip.ParsePrefix(cidr)
	if err != nil || !p.Addr().Is4() {
		return netip.Prefix{}, fmt.Errorf("%w: %q is not an IPv4 address range in CIDR form", ErrInvalid, cidr)
	}
	if p.Masked() != p {
		return netip.Prefix{}, fmt.Errorf("%w: %s is not a network address (did you mean %s?)", ErrInvalid, cidr, p.Masked())
	}
	if p.Bits() < minPrefixBits || p.Bits() > maxPrefixBits {
		return netip.Prefix{}, fmt.Errorf("%w: the prefix length of %s must be between /%d and /%d", ErrInvalid, cidr, minPrefixBits, maxPrefixBits)
	}
	return p, nil
}

// parseSubnetGroupRange parses the range of a subnet group.
func parseSubnetGroupRange(cidr string) (netip.Prefix, error) {
	p, err := parseRange(cidr)
	if err != nil {
		return netip.Prefix{}, err
	}
	for _, r := range subnetGroupRanges {
		if contains(r, p) {
			return p, nil
		}
	}
	return netip.Prefix{}, fmt.Errorf("%w: %s is outside 10.0.0.0/8, 172.16.0.0/12, 192.168.0.0/16 and 100.64.0.0/10", ErrInvalid, cidr)
}

// contains reports whether inner lies entirely within outer.
func contains(outer, inner netip.Prefix) bool {
	return outer.Bits() <= inner.Bits() && outer.Contains(inner.Addr())
}

// offsetIn returns the position of addr within p, the network address being 0.
func offsetIn(p netip.Prefix, addr netip.Addr) uint32 {
	return toUint32(addr) - toUint32(p.Addr())
}

// sizeOf returns the number of addresses in p.
func sizeOf(p netip.Prefix) uint32 { return 1 << (32 - p.Bits()) }

func toUint32(a netip.Addr) uint32 {
	b := a.As4()
	return uint32(b[0])<<24 | uint32(b[1])<<16 | uint32(b[2])<<8 | uint32(b[3])
}

func fromUint32(n uint32) netip.Addr {
	return netip.AddrFrom4([4]byte{byte(n >> 24), byte(n >> 16), byte(n >> 8), byte(n)})
}

// reserved reports whether the address at offset in p is one the system keeps.
func reserved(p netip.Prefix, offset uint32) bool {
	return offset < reservedHead || offset >= sizeOf(p)-reservedTail
}

// allocate picks an address of the subnet range p that is not in used: the
// requested one, or the lowest free one when requested is nil.
func allocate(p netip.Prefix, used map[string]bool, requested *string) (string, error) {
	if requested != nil {
		addr, err := netip.ParseAddr(*requested)
		if err != nil || !addr.Is4() {
			return "", fmt.Errorf("%w: %q is not an IPv4 address", ErrInvalid, *requested)
		}
		if !p.Contains(addr) {
			return "", fmt.Errorf("%w: %s is outside the subnet's range %s", ErrInvalid, addr, p)
		}
		if reserved(p, offsetIn(p, addr)) {
			return "", fmt.Errorf("%w: %s is reserved by the system (the first %d addresses and the last one of %s)", ErrInvalid, addr, reservedHead, p)
		}
		if used[addr.String()] {
			return "", fmt.Errorf("%w: %s is already assigned", ErrConflict, addr)
		}
		return addr.String(), nil
	}
	base := toUint32(p.Addr())
	for off := uint32(reservedHead); off < sizeOf(p)-reservedTail; off++ {
		if addr := fromUint32(base + off).String(); !used[addr] {
			return addr, nil
		}
	}
	return "", fmt.Errorf("%w: no free address left in %s", ErrConflict, p)
}

// srnLocationPrefix precedes the zone or region code in an SRN's location.
const srnLocationPrefix = "sakura-"

// formatSRN builds the SRN of a resource in a zone or region.
func formatSRN(location, kind, id string) string {
	return srn.SRN{Version: 1, Location: srnLocationPrefix + location, Resource: kind, ID: id}.String()
}

// parseSRN parses an SRN that must name a resource of the given kind, and
// returns its zone or region code and its ID.
func parseSRN(s, kind string) (location, id string, err error) {
	parsed, err := srn.Parse(s)
	if err != nil {
		return "", "", fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	if parsed.Resource != kind {
		return "", "", fmt.Errorf("%w: %q is not the SRN of a %s", ErrInvalid, s, kind)
	}
	location, ok := strings.CutPrefix(parsed.Location, srnLocationPrefix)
	if !ok || location == "" {
		return "", "", fmt.Errorf("%w: the location of %q must be %s<zone or region>", ErrInvalid, s, srnLocationPrefix)
	}
	return location, parsed.ID, nil
}

// validLocation reports whether a zone or region code can be the location of
// an SRN: the SRN built from it must parse back to the same code, which rules
// out an empty code, one containing the SRN separator and one too long. The
// codes are not checked against the zones the real service is offered in, so
// the mock keeps working as zones are added.
func validLocation(code string) bool {
	location, id, err := parseSRN(formatSRN(code, KindSubnet, "1"), KindSubnet)
	return err == nil && location == code && id == "1"
}

// zoneInRegion reports whether a zone code belongs to a region: a zone is
// named after its region plus one lowercase letter (is1c is in is1).
func zoneInRegion(zone, region string) bool {
	suffix, ok := strings.CutPrefix(zone, region)
	return ok && region != "" && len(suffix) == 1 && suffix[0] >= 'a' && suffix[0] <= 'z'
}
