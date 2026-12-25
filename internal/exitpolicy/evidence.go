package exitpolicy

import (
	"net/netip"
	"strings"
)

// CheckExitEvidence decides whether an observed exit is usable as evidence: a
// public IPv4 address carrying country information that belongs to that same
// address. It takes no position on which country or region is acceptable —
// that is the operator's policy, expressed in Policy and evaluated there.
//
// It never returns Failed. Missing or unusable evidence is Unknown, which
// keeps the gate closed: MarchWarden cannot confirm the network environment, so it
// does not open external access. Only a configured policy produces Failed.
//
// The check applies to observed EXIT addresses, never to destination servers
// or proxy entry points.
func CheckExitEvidence(ip string, location *Location) (State, string) {
	address, err := netip.ParseAddr(ip)
	if err != nil || !address.Is4() || !address.IsGlobalUnicast() || address.IsPrivate() {
		return Unknown, "尚未取得有效的检测出口"
	}
	if location == nil || location.IP != address.String() {
		return Unknown, "无法确认出口国家或地区，外网保持关闭"
	}
	country := strings.ToUpper(strings.TrimSpace(location.CountryCode))
	if len(country) != 2 || country[0] < 'A' || country[0] > 'Z' || country[1] < 'A' || country[1] > 'Z' || country == "ZZ" || country == "XX" {
		return Unknown, "无法确认出口国家或地区，外网保持关闭"
	}
	return Passed, "已取得检测出口的国家或地区信息"
}
