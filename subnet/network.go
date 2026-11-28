// Package subnet provides core domain types and calculations for IP subnet operations.
package subnet

import (
	"fmt"
	"math/big"
	"net/netip"

	"github.com/JakeTRogers/subnetCalc/logger"
)

// MaxGeneratedSubnets is the safety limit for subnet splitting operations.
// This prevents accidental memory exhaustion from very large splits.
const MaxGeneratedSubnets = 1_000_000

// Network represents an IP network with calculated properties.
//
// Host Addresses follow RFC 3021 and RFC 6164 (see docs/adr/0001-rfc-aware-host-addresses.md):
// only IPv4 Networks of /30 and shorter have a Broadcast Address. For every other
// Network, BroadcastAddr is the zero netip.Addr; check it with IsValid before use.
type Network struct {
	CIDR          netip.Prefix `json:"cidr"`
	NetworkAddr   netip.Addr   `json:"networkAddr"`
	BroadcastAddr netip.Addr   `json:"broadcastAddr,omitzero"` // zero when the Network has no Broadcast Address
	FirstHostIP   netip.Addr   `json:"firstIP"`
	LastHostIP    netip.Addr   `json:"lastIP"`
	SubnetMask    netip.Addr   `json:"subnetMask"`
	MaskBits      int          `json:"maskBits"`
	MaxHosts      *big.Int     `json:"maxHosts"`
	Subnets       []Network    `json:"subnets,omitempty"`
}

// NewNetwork creates a Network from a CIDR string.
func NewNetwork(cidr string) (Network, error) {
	log := logger.GetLogger()
	log.Debug().Str("cidr", cidr).Msg("creating network")

	prefix, err := netip.ParsePrefix(cidr)
	if err != nil {
		return Network{}, fmt.Errorf("invalid CIDR %q: %w", cidr, err)
	}
	n := NewNetworkFromPrefix(prefix)
	log.Debug().Str("cidr", n.CIDR.String()).Int("mask_bits", n.MaskBits).Msg("network created successfully")
	return n, nil
}

// NewNetworkFromPrefix creates a Network from a netip.Prefix.
func NewNetworkFromPrefix(prefix netip.Prefix) Network {
	// Normalize to network address
	prefix = netip.PrefixFrom(prefix.Masked().Addr(), prefix.Bits())

	n := Network{
		CIDR:        prefix,
		NetworkAddr: prefix.Addr(),
		MaskBits:    prefix.Bits(),
	}

	// Calculate subnet mask
	n.SubnetMask = CalculateSubnetMask(prefix.Bits(), prefix.Addr().BitLen())

	lastAddr := n.LastAddr()
	addrBits := prefix.Addr().BitLen()
	hostBits := addrBits - prefix.Bits()

	switch {
	case hostBits <= 1:
		// Two-address (/31, /127) and single-address (/32, /128) Networks:
		// every address is a Host Address.
		n.FirstHostIP = n.NetworkAddr
		n.LastHostIP = lastAddr
	case prefix.Addr().Is4():
		n.BroadcastAddr = lastAddr
		n.FirstHostIP = n.NetworkAddr.Next()
		n.LastHostIP = lastAddr.Prev()
	default:
		// IPv6 has no Broadcast Address; only the Network Address is excluded.
		n.FirstHostIP = n.NetworkAddr.Next()
		n.LastHostIP = lastAddr
	}

	n.MaxHosts = CalculateMaxHosts(addrBits, prefix.Bits())

	return n
}

// LastAddr returns the last address of the Network. For IPv4 /30 and shorter
// this is the Broadcast Address; other Networks have none.
func (n Network) LastAddr() netip.Addr {
	return CalculateBroadcastAddr(n.NetworkAddr, n.SubnetMask)
}

// Split divides this network into subnets of the specified prefix length.
func (n *Network) Split(targetBits int) error {
	log := logger.GetLogger()
	log.Debug().Str("cidr", n.CIDR.String()).Int("current_bits", n.MaskBits).Int("target_bits", targetBits).Msg("splitting network")

	if targetBits <= n.MaskBits {
		return fmt.Errorf("target prefix /%d must be larger than network prefix /%d", targetBits, n.MaskBits)
	}

	maxBits := n.CIDR.Addr().BitLen()
	if targetBits > maxBits {
		return fmt.Errorf("target prefix /%d exceeds maximum /%d for this address family", targetBits, maxBits)
	}

	// Guard against generating an enormous number of subnets (and against int overflow).
	diff := targetBits - n.MaskBits
	numSubnets := new(big.Int).Lsh(big.NewInt(1), uint(diff))
	if !numSubnets.IsInt64() {
		return fmt.Errorf("requested split would generate too many subnets")
	}
	if numSubnets.Int64() > MaxGeneratedSubnets {
		return fmt.Errorf("requested split would generate %d subnets (limit %d)", numSubnets.Int64(), int64(MaxGeneratedSubnets))
	}

	log.Trace().Int64("subnet_count", numSubnets.Int64()).Msg("generating subnets")
	n.Subnets = GenerateSubnets(n.CIDR, targetBits)
	log.Debug().Int("subnet_count", len(n.Subnets)).Msg("network split completed")
	return nil
}

// GenerateSubnets creates all subnets of targetBits size within the given prefix.
func GenerateSubnets(prefix netip.Prefix, targetBits int) []Network {
	diff := targetBits - prefix.Bits()
	// Calculate number of subnets: 2^(targetBits - currentBits)
	numSubnets := 1 << diff
	subnets := make([]Network, 0, numSubnets)

	currentAddr := prefix.Addr()
	for range numSubnets {
		subnetPrefix := netip.PrefixFrom(currentAddr, targetBits)
		subnet := NewNetworkFromPrefix(subnetPrefix)
		subnets = append(subnets, subnet)

		// Move to next subnet's network address
		currentAddr = subnet.LastAddr().Next()
	}

	return subnets
}

// CalculateSubnetMask generates a subnet mask for the given mask bits and address size.
func CalculateSubnetMask(maskBits, addrBits int) netip.Addr {
	maskBytes := make([]byte, addrBits/8)
	remainingBits := maskBits

	for i := range maskBytes {
		if remainingBits >= 8 {
			maskBytes[i] = 0xFF
			remainingBits -= 8
		} else if remainingBits > 0 {
			maskBytes[i] = byte(0xFF << (8 - remainingBits))
			remainingBits = 0
		}
	}

	// Error is safe to ignore: maskBytes length is addrBits/8, which is always
	// 4 (IPv4) or 16 (IPv6) bytes when derived from a valid netip.Addr.
	addr, _ := netip.AddrFromSlice(maskBytes)
	return addr
}

// CalculateBroadcastAddr computes the broadcast address from network address and subnet mask.
func CalculateBroadcastAddr(networkAddr, subnetMask netip.Addr) netip.Addr {
	netBytes := networkAddr.AsSlice()
	maskBytes := subnetMask.AsSlice()
	broadcastBytes := make([]byte, len(netBytes))

	for i := range netBytes {
		broadcastBytes[i] = netBytes[i] | ^maskBytes[i]
	}

	// Error is safe to ignore: broadcastBytes has same length as netBytes,
	// which is always 4 (IPv4) or 16 (IPv6) bytes from a valid netip.Addr.
	addr, _ := netip.AddrFromSlice(broadcastBytes)
	return addr
}

// CalculateMaxHosts returns the Host Count of a Network: 1 for /32 and /128,
// 2 for /31 and /127, total - 2 for IPv4 /30 and shorter, and total - 1 for
// IPv6 /126 and shorter, which has no Broadcast Address.
// Uses big.Int to handle IPv6 networks without overflow.
func CalculateMaxHosts(addrBits, maskBits int) *big.Int {
	hostBits := addrBits - maskBits
	if hostBits < 0 {
		return big.NewInt(0)
	}

	total := new(big.Int).Lsh(big.NewInt(1), uint(hostBits))
	switch {
	case hostBits <= 1:
		return total
	case addrBits == 32:
		// Exclude the Network Address and Broadcast Address.
		return total.Sub(total, big.NewInt(2))
	default:
		// Exclude the Network Address.
		return total.Sub(total, big.NewInt(1))
	}
}
