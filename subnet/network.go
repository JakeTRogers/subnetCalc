// Package subnet provides core domain types and calculations for IP subnet operations.
package subnet

import (
	"fmt"
	"math/big"
	"net/netip"

	"github.com/JakeTRogers/subnetCalc/logger"
)

// MaxGeneratedSubnets is the safety limit for Divide.
// This prevents accidental memory exhaustion from dividing into very many Subnets.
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
	FirstHostAddr netip.Addr   `json:"firstIP"`
	LastHostAddr  netip.Addr   `json:"lastIP"`
	SubnetMask    netip.Addr   `json:"subnetMask"`
	PrefixLength  int          `json:"maskBits"`
	HostCount     *big.Int     `json:"maxHosts"`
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
	log.Debug().Str("cidr", n.CIDR.String()).Int("prefix_length", n.PrefixLength).Msg("network created successfully")
	return n, nil
}

// NewNetworkFromPrefix creates a Network from a netip.Prefix.
func NewNetworkFromPrefix(prefix netip.Prefix) Network {
	// Normalize to the Network Address
	prefix = netip.PrefixFrom(prefix.Masked().Addr(), prefix.Bits())

	n := Network{
		CIDR:         prefix,
		NetworkAddr:  prefix.Addr(),
		PrefixLength: prefix.Bits(),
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
		n.FirstHostAddr = n.NetworkAddr
		n.LastHostAddr = lastAddr
	case prefix.Addr().Is4():
		n.BroadcastAddr = lastAddr
		n.FirstHostAddr = n.NetworkAddr.Next()
		n.LastHostAddr = lastAddr.Prev()
	default:
		// IPv6 has no Broadcast Address; only the Network Address is excluded.
		n.FirstHostAddr = n.NetworkAddr.Next()
		n.LastHostAddr = lastAddr
	}

	n.HostCount = CalculateHostCount(addrBits, prefix.Bits())

	return n
}

// LastAddr returns the last address of the Network. For IPv4 /30 and shorter
// this is the Broadcast Address; other Networks have none.
func (n Network) LastAddr() netip.Addr {
	return CalculateLastAddr(n.NetworkAddr, n.SubnetMask)
}

// Divide carves the Network into all Subnets of the given Prefix Length and
// stores them in n.Subnets.
func (n *Network) Divide(prefixLength int) error {
	log := logger.GetLogger()
	log.Debug().Str("cidr", n.CIDR.String()).Int("prefix_length", n.PrefixLength).Int("target_prefix_length", prefixLength).Msg("dividing network")

	if prefixLength <= n.PrefixLength {
		return fmt.Errorf("target prefix length /%d must be longer than the network's /%d", prefixLength, n.PrefixLength)
	}

	maxPrefixLength := n.CIDR.Addr().BitLen()
	if prefixLength > maxPrefixLength {
		return fmt.Errorf("target prefix length /%d exceeds maximum /%d for this address family", prefixLength, maxPrefixLength)
	}

	if err := CheckSubnetLimit(n.PrefixLength, prefixLength); err != nil {
		return err
	}

	log.Trace().Int("subnet_count", 1<<(prefixLength-n.PrefixLength)).Msg("generating subnets")
	n.Subnets = divideUnchecked(n.CIDR, prefixLength)
	log.Debug().Int("subnet_count", len(n.Subnets)).Msg("network divided")
	return nil
}

// CheckSubnetLimit returns an error if dividing a Network with the given Prefix
// Length into Subnets of targetPrefixLength would generate more than
// MaxGeneratedSubnets Subnets. targetPrefixLength must be longer than prefixLength.
func CheckSubnetLimit(prefixLength, targetPrefixLength int) error {
	diff := targetPrefixLength - prefixLength
	// 2^diff overflows int64 from diff 63 on; report the power instead.
	if diff >= 63 {
		return fmt.Errorf("dividing would generate 2^%d subnets (limit %d)", diff, MaxGeneratedSubnets)
	}
	if numSubnets := int64(1) << diff; numSubnets > MaxGeneratedSubnets {
		return fmt.Errorf("dividing would generate %d subnets (limit %d)", numSubnets, MaxGeneratedSubnets)
	}
	return nil
}

// divideUnchecked returns all Subnets of the given Prefix Length within prefix.
// It does not apply MaxGeneratedSubnets; callers must check CheckSubnetLimit first.
func divideUnchecked(prefix netip.Prefix, prefixLength int) []Network {
	diff := prefixLength - prefix.Bits()
	// Number of Subnets: 2^(target Prefix Length - current Prefix Length)
	numSubnets := 1 << diff
	subnets := make([]Network, 0, numSubnets)

	currentAddr := prefix.Addr()
	for range numSubnets {
		subnetPrefix := netip.PrefixFrom(currentAddr, prefixLength)
		subnet := NewNetworkFromPrefix(subnetPrefix)
		subnets = append(subnets, subnet)

		// Move to the next Subnet's Network Address
		currentAddr = subnet.LastAddr().Next()
	}

	return subnets
}

// CalculateSubnetMask generates a subnet mask for the given Prefix Length and address size.
func CalculateSubnetMask(prefixLength, addrBits int) netip.Addr {
	maskBytes := make([]byte, addrBits/8)
	remainingBits := prefixLength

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

// CalculateLastAddr computes the last address of a Network from its Network
// Address and subnet mask. For IPv4 /30 and shorter, this is the Broadcast Address.
func CalculateLastAddr(networkAddr, subnetMask netip.Addr) netip.Addr {
	netBytes := networkAddr.AsSlice()
	maskBytes := subnetMask.AsSlice()
	lastBytes := make([]byte, len(netBytes))

	for i := range netBytes {
		lastBytes[i] = netBytes[i] | ^maskBytes[i]
	}

	// Error is safe to ignore: lastBytes has same length as netBytes,
	// which is always 4 (IPv4) or 16 (IPv6) bytes from a valid netip.Addr.
	addr, _ := netip.AddrFromSlice(lastBytes)
	return addr
}

// CalculateHostCount returns the Host Count of a Network: 1 for /32 and /128,
// 2 for /31 and /127, total - 2 for IPv4 /30 and shorter, and total - 1 for
// IPv6 /126 and shorter, which has no Broadcast Address.
// Uses big.Int to handle IPv6 networks without overflow.
func CalculateHostCount(addrBits, prefixLength int) *big.Int {
	hostBits := addrBits - prefixLength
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
