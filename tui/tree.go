package tui

import (
	"encoding/json"
	"math/big"
	"net/netip"

	"github.com/JakeTRogers/subnetCalc/subnet"
)

// SubnetNode represents a node in the subnet tree hierarchy.
// Each node embeds network information and can be split into two Subnets,
// or joined with its sibling back into their Supernet.
type SubnetNode struct {
	Network  subnet.Network // Network holds the subnet calculation details
	Parent   *SubnetNode    // Supernet node, nil for root
	Children []*SubnetNode  // The two Subnets when split
	IsSplit  bool           // Whether this node has been split
}

// CIDR returns the network prefix (e.g., 192.168.1.0/24).
func (n *SubnetNode) CIDR() netip.Prefix {
	return n.Network.CIDR
}

// FirstHostAddr returns the first Host Address of the Host Range.
func (n *SubnetNode) FirstHostAddr() netip.Addr {
	return n.Network.FirstHostAddr
}

// LastHostAddr returns the last Host Address of the Host Range.
func (n *SubnetNode) LastHostAddr() netip.Addr {
	return n.Network.LastHostAddr
}

// BroadcastAddr returns the Broadcast Address, or the zero netip.Addr for
// IPv4 /31 and /32 and all IPv6 Networks, which have none.
func (n *SubnetNode) BroadcastAddr() netip.Addr {
	return n.Network.BroadcastAddr
}

// SubnetMask returns the subnet mask as an address.
func (n *SubnetNode) SubnetMask() netip.Addr {
	return n.Network.SubnetMask
}

// HostCount returns the Host Count (capped at max uint for large IPv6 networks).
func (n *SubnetNode) HostCount() uint {
	// For display in TUI, cap at max uint
	if !n.Network.HostCount.IsUint64() {
		return ^uint(0) // Max uint value
	}
	hostCount := n.Network.HostCount.Uint64()
	if hostCount > uint64(^uint(0)) {
		return ^uint(0)
	}
	return uint(hostCount)
}

// ExportNode is a JSON-serializable representation of a subnet node.
// It mirrors SubnetNode but uses string representations suitable for JSON output.
type ExportNode struct {
	CIDR          string        `json:"cidr"`                    // Network in CIDR notation
	FirstHostAddr string        `json:"firstIP"`                 // First Host Address
	LastHostAddr  string        `json:"lastIP"`                  // Last Host Address
	BroadcastAddr string        `json:"broadcastAddr,omitempty"` // Broadcast Address, omitted when the Network has none
	SubnetMask    string        `json:"subnetMask"`              // Subnet mask
	HostCount     *big.Int      `json:"hosts"`                   // Host Count
	Children      []*ExportNode `json:"children,omitempty"`      // The two Subnets if split
}

// createSubnetNode creates a new subnet node from a prefix, with supernet as
// its Supernet node (nil for the root).
func createSubnetNode(prefix netip.Prefix, supernet *SubnetNode) *SubnetNode {
	return &SubnetNode{
		Network: subnet.NewNetworkFromPrefix(prefix),
		Parent:  supernet,
	}
}

// Split halves a subnet node into two Subnets whose Prefix Length is one greater.
// Returns true if the split was successful, false if already split or already at
// the address family's maximum prefix length (/32 for IPv4, /128 for IPv6).
func (n *SubnetNode) Split() bool {
	cidr := n.Network.CIDR
	if n.IsSplit || cidr.Bits() >= cidr.Addr().BitLen() {
		return false
	}

	newBits := cidr.Bits() + 1
	networkAddr := cidr.Masked().Addr()

	// First Subnet: same Network Address, longer Prefix Length
	child1Prefix := netip.PrefixFrom(networkAddr, newBits)
	n.Children = append(n.Children, createSubnetNode(child1Prefix, n))

	// Second Subnet: the address after the first Subnet's last address
	child2Addr := n.Children[0].Network.LastAddr().Next()
	child2Prefix := netip.PrefixFrom(child2Addr, newBits)
	n.Children = append(n.Children, createSubnetNode(child2Prefix, n))

	n.IsSplit = true
	return true
}

// Divide carves the node into all Subnets of the given Prefix Length by
// splitting repeatedly. For example, Divide(26) on a /24 creates four /26 Subnets.
func (n *SubnetNode) Divide(prefixLength int) {
	if n.Network.CIDR.Bits() >= prefixLength {
		return
	}

	// Split this node
	if !n.Split() {
		return
	}

	// Recursively divide the Subnets
	for _, child := range n.Children {
		child.Divide(prefixLength)
	}
}

// Join joins all Subnets back into this node, undoing any splits.
// Returns true if joined, false if the node was not split.
func (n *SubnetNode) Join() bool {
	if !n.IsSplit {
		return false
	}

	// Recursively join the Subnets first
	for _, child := range n.Children {
		child.Join()
	}

	n.Children = nil
	n.IsSplit = false
	return true
}

// toExportNode converts SubnetNode tree to ExportNode tree.
func (n *SubnetNode) toExportNode() *ExportNode {
	export := &ExportNode{
		CIDR:          n.Network.CIDR.String(),
		FirstHostAddr: n.Network.FirstHostAddr.String(),
		LastHostAddr:  n.Network.LastHostAddr.String(),
		SubnetMask:    n.Network.SubnetMask.String(),
		HostCount:     n.Network.HostCount,
	}
	if n.Network.BroadcastAddr.IsValid() {
		export.BroadcastAddr = n.Network.BroadcastAddr.String()
	}

	for _, child := range n.Children {
		export.Children = append(export.Children, child.toExportNode())
	}

	return export
}

// ExportJSON returns the subnet tree as a formatted JSON string.
// The output includes the full tree structure with all split Subnets.
func (n *SubnetNode) ExportJSON() (string, error) {
	export := n.toExportNode()
	jsonBytes, err := json.MarshalIndent(export, "", "  ")
	if err != nil {
		return "", err
	}
	return string(jsonBytes), nil
}

// getAncestorAtPrefixLength returns the ancestor at a specific Prefix Length.
func getAncestorAtPrefixLength(node *SubnetNode, prefixLength int) *SubnetNode {
	if node == nil {
		return nil
	}
	if node.Network.CIDR.Bits() == prefixLength {
		return node
	}
	return getAncestorAtPrefixLength(node.Parent, prefixLength)
}

// collectLeaves recursively collects all leaf nodes into the provided slice.
func collectLeaves(node *SubnetNode, leaves *[]*SubnetNode) {
	if node == nil {
		return
	}

	if !node.IsSplit {
		*leaves = append(*leaves, node)
	} else {
		for _, child := range node.Children {
			collectLeaves(child, leaves)
		}
	}
}

// DeepCopy creates an independent deep copy of the subnet tree.
// The new tree has the same structure and Network values but separate memory,
// allowing modifications without affecting the original. supernet becomes the
// copy's Supernet node; pass nil when copying the root.
func (n *SubnetNode) DeepCopy(supernet *SubnetNode) *SubnetNode {
	if n == nil {
		return nil
	}
	nodeCopy := &SubnetNode{
		Network: n.Network, // Network is a value type, safe to copy directly
		Parent:  supernet,
		IsSplit: n.IsSplit,
	}
	for _, child := range n.Children {
		nodeCopy.Children = append(nodeCopy.Children, child.DeepCopy(nodeCopy))
	}
	return nodeCopy
}
