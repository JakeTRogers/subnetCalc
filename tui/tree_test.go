package tui

import (
	"encoding/json"
	"net/netip"
	"strings"
	"testing"
)

func TestCreateSubnetNode_IPv4_variations(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		cidr          string
		wantFirstIP   string
		wantLastIP    string
		wantBroadcast string
		wantMask      string
		wantHostCount uint
	}{
		{
			name:          "IPv4 /24",
			cidr:          "192.168.1.0/24",
			wantFirstIP:   "192.168.1.1",
			wantLastIP:    "192.168.1.254",
			wantBroadcast: "192.168.1.255",
			wantMask:      "255.255.255.0",
			wantHostCount: 254,
		},
		{
			name:          "IPv4 /25",
			cidr:          "10.0.0.0/25",
			wantFirstIP:   "10.0.0.1",
			wantLastIP:    "10.0.0.126",
			wantBroadcast: "10.0.0.127",
			wantMask:      "255.255.255.128",
			wantHostCount: 126,
		},
		{
			name:          "IPv4 /30",
			cidr:          "172.16.0.0/30",
			wantFirstIP:   "172.16.0.1",
			wantLastIP:    "172.16.0.2",
			wantBroadcast: "172.16.0.3",
			wantMask:      "255.255.255.252",
			wantHostCount: 2,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			node := createSubnetNode(netip.MustParsePrefix(tt.cidr), nil)
			if got := node.FirstHostAddr().String(); got != tt.wantFirstIP {
				t.Fatalf("FirstHostAddr = %s, want %s", got, tt.wantFirstIP)
			}
			if got := node.LastHostAddr().String(); got != tt.wantLastIP {
				t.Fatalf("LastHostAddr = %s, want %s", got, tt.wantLastIP)
			}
			if got := node.BroadcastAddr().String(); got != tt.wantBroadcast {
				t.Fatalf("BroadcastAddr = %s, want %s", got, tt.wantBroadcast)
			}
			if got := node.SubnetMask().String(); got != tt.wantMask {
				t.Fatalf("SubnetMask = %s, want %s", got, tt.wantMask)
			}
			if got := node.HostCount(); got != tt.wantHostCount {
				t.Fatalf("HostCount = %d, want %d", got, tt.wantHostCount)
			}
		})
	}
}

func TestCreateSubnetNode_IPv6_hostsCapped(t *testing.T) {
	t.Parallel()
	node := createSubnetNode(netip.MustParsePrefix("2001:db8::/64"), nil)
	if node.CIDR().Addr().Is4() {
		t.Fatalf("expected IPv6 node")
	}
	// A /64 network has 2^64 - 1 Host Addresses (IPv6 has no Broadcast Address),
	// which still fits in uint64. Larger networks (e.g., /32) are capped at max uint.
	expectedHosts := uint(1<<64 - 1)
	if node.HostCount() != expectedHosts {
		t.Fatalf("HostCount = %d, want %d", node.HostCount(), expectedHosts)
	}
}

func TestSubnetNode_Split(t *testing.T) {
	t.Parallel()
	node := createSubnetNode(netip.MustParsePrefix("192.168.1.0/24"), nil)
	if ok := node.Split(); !ok {
		t.Fatalf("Split() = false, want true")
	}
	if !node.IsSplit {
		t.Fatalf("IsSplit = false, want true")
	}
	if len(node.Children) != 2 {
		t.Fatalf("Children = %d, want 2", len(node.Children))
	}
	if got, want := node.Children[0].CIDR().String(), "192.168.1.0/25"; got != want {
		t.Fatalf("child1 CIDR = %s, want %s", got, want)
	}
	if got, want := node.Children[1].CIDR().String(), "192.168.1.128/25"; got != want {
		t.Fatalf("child2 CIDR = %s, want %s", got, want)
	}

	// Split again should be a no-op.
	if ok := node.Split(); ok {
		t.Fatalf("second Split() = true, want false")
	}
}

func TestSubnetNode_Split_atLimit(t *testing.T) {
	t.Parallel()
	for _, cidr := range []string{"192.168.1.1/32", "2001:db8::1/128"} {
		node := createSubnetNode(netip.MustParsePrefix(cidr), nil)
		if ok := node.Split(); ok {
			t.Errorf("Split(%s) = true, want false", cidr)
		}
	}
}

func TestSubnetNode_Split_downToMaxPrefix(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		cidr string
		want []string // leaves after each successive Split of the first leaf
	}{
		{
			name: "IPv4 /30 to /32",
			cidr: "10.0.0.0/30",
			want: []string{"10.0.0.0/31", "10.0.0.2/31", "10.0.0.0/32", "10.0.0.1/32"},
		},
		{
			name: "IPv6 /126 to /128",
			cidr: "2001:db8::/126",
			want: []string{"2001:db8::/127", "2001:db8::2/127", "2001:db8::/128", "2001:db8::1/128"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := createSubnetNode(netip.MustParsePrefix(tt.cidr), nil)
			if !root.Split() {
				t.Fatalf("Split(%s) = false, want true", root.CIDR())
			}
			if !root.Children[0].Split() {
				t.Fatalf("Split(%s) = false, want true", root.Children[0].CIDR())
			}
			got := []string{
				root.Children[0].CIDR().String(), root.Children[1].CIDR().String(),
				root.Children[0].Children[0].CIDR().String(), root.Children[0].Children[1].CIDR().String(),
			}
			for i := range tt.want {
				if got[i] != tt.want[i] {
					t.Errorf("node %d = %s, want %s", i, got[i], tt.want[i])
				}
			}

			root.Children[0].Join()
			root.Join()
			if root.IsSplit || len(root.Children) != 0 || root.CIDR().String() != tt.cidr {
				t.Errorf("after Join: %s split=%v children=%d, want %s unsplit", root.CIDR(), root.IsSplit, len(root.Children), tt.cidr)
			}
		})
	}
}

func TestSubnetNode_ExportJSON_broadcastAddr(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		cidr          string
		wantFirstIP   string
		wantLastIP    string
		wantHostCount float64
		wantBroadcast string // empty means the broadcastAddr key is absent
	}{
		{name: "IPv4 /30", cidr: "10.0.0.0/30", wantFirstIP: "10.0.0.1", wantLastIP: "10.0.0.2", wantHostCount: 2, wantBroadcast: "10.0.0.3"},
		{name: "IPv4 /31", cidr: "10.0.0.0/31", wantFirstIP: "10.0.0.0", wantLastIP: "10.0.0.1", wantHostCount: 2},
		{name: "IPv4 /32", cidr: "10.0.0.1/32", wantFirstIP: "10.0.0.1", wantLastIP: "10.0.0.1", wantHostCount: 1},
		{name: "IPv6 /126", cidr: "2001:db8::/126", wantFirstIP: "2001:db8::1", wantLastIP: "2001:db8::3", wantHostCount: 3},
		{name: "IPv6 /127", cidr: "2001:db8::/127", wantFirstIP: "2001:db8::", wantLastIP: "2001:db8::1", wantHostCount: 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			node := createSubnetNode(netip.MustParsePrefix(tt.cidr), nil)
			out, err := node.ExportJSON()
			if err != nil {
				t.Fatalf("ExportJSON() error = %v", err)
			}
			var got map[string]any
			if err := json.Unmarshal([]byte(out), &got); err != nil {
				t.Fatalf("ExportJSON() is not valid JSON: %v", err)
			}
			if got["firstIP"] != tt.wantFirstIP || got["lastIP"] != tt.wantLastIP {
				t.Errorf("range = %v - %v, want %s - %s", got["firstIP"], got["lastIP"], tt.wantFirstIP, tt.wantLastIP)
			}
			if got["hosts"] != tt.wantHostCount {
				t.Errorf("hosts = %v, want %v", got["hosts"], tt.wantHostCount)
			}
			b, exists := got["broadcastAddr"]
			switch {
			case tt.wantBroadcast == "" && exists:
				t.Errorf("broadcastAddr = %v, want key absent", b)
			case tt.wantBroadcast != "" && b != tt.wantBroadcast:
				t.Errorf("broadcastAddr = %v, want %s", b, tt.wantBroadcast)
			}
			if strings.Contains(out, "invalid IP") {
				t.Errorf("ExportJSON() contains %q:\n%s", "invalid IP", out)
			}
		})
	}
}

func TestSubnetNode_Join(t *testing.T) {
	t.Parallel()
	node := createSubnetNode(netip.MustParsePrefix("192.168.1.0/24"), nil)
	_ = node.Split()
	if ok := node.Join(); !ok {
		t.Fatalf("Join() = false, want true")
	}
	if node.IsSplit {
		t.Fatalf("IsSplit = true, want false")
	}
	if len(node.Children) != 0 {
		t.Fatalf("Children = %d, want 0", len(node.Children))
	}
}

func TestSubnetNode_Divide_collectLeaves(t *testing.T) {
	t.Parallel()
	node := createSubnetNode(netip.MustParsePrefix("192.168.0.0/24"), nil)
	node.Divide(26)

	var leaves []*SubnetNode
	collectLeaves(node, &leaves)
	if len(leaves) != 4 {
		t.Fatalf("leaves = %d, want 4", len(leaves))
	}

	want := []string{
		"192.168.0.0/26",
		"192.168.0.64/26",
		"192.168.0.128/26",
		"192.168.0.192/26",
	}
	for i := range want {
		if got := leaves[i].CIDR().String(); got != want[i] {
			t.Fatalf("leaf[%d] CIDR = %s, want %s", i, got, want[i])
		}
	}
}

func TestGetAncestorAtPrefixLength_variations(t *testing.T) {
	t.Parallel()
	root := createSubnetNode(netip.MustParsePrefix("192.168.0.0/24"), nil)
	root.Split()                 // /25
	_ = root.Children[0].Split() // /26 under first /25

	leaf := root.Children[0].Children[0]
	if leaf.CIDR().Bits() != 26 {
		t.Fatalf("expected /26 leaf, got /%d", leaf.CIDR().Bits())
	}

	tests := []struct {
		name         string
		prefixLength int
		wantBits     int
	}{
		{name: "self", prefixLength: 26, wantBits: 26},
		{name: "parent", prefixLength: 25, wantBits: 25},
		{name: "root", prefixLength: 24, wantBits: 24},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			anc := getAncestorAtPrefixLength(leaf, tt.prefixLength)
			if anc == nil {
				t.Fatalf("ancestor is nil")
			}
			if got := anc.CIDR().Bits(); got != tt.wantBits {
				t.Fatalf("ancestor bits = %d, want %d", got, tt.wantBits)
			}
		})
	}
}

func TestSubnetNode_ExportJSON(t *testing.T) {
	t.Parallel()
	node := createSubnetNode(netip.MustParsePrefix("192.168.1.0/24"), nil)
	jsonStr, err := node.ExportJSON()
	if err != nil {
		t.Fatalf("ExportJSON() error = %v", err)
	}

	var exported ExportNode
	if err := json.Unmarshal([]byte(jsonStr), &exported); err != nil {
		t.Fatalf("unmarshal export json: %v", err)
	}
	if exported.CIDR != "192.168.1.0/24" {
		t.Fatalf("exported CIDR = %q, want %q", exported.CIDR, "192.168.1.0/24")
	}
	if exported.FirstHostAddr == "" || exported.LastHostAddr == "" {
		t.Fatalf("exported first/last IP should not be empty")
	}
}

// A /32 holds more Host Addresses than a uint can count.
func TestSubnetNode_ExportJSON_largeHostCount(t *testing.T) {
	t.Parallel()
	node := createSubnetNode(netip.MustParsePrefix("2001:db8::/32"), nil)
	jsonStr, err := node.ExportJSON()
	if err != nil {
		t.Fatalf("ExportJSON() error = %v", err)
	}

	if want := `"hosts": ` + node.Network.HostCount.String() + "\n"; !strings.Contains(jsonStr, want) {
		t.Errorf("ExportJSON() does not contain %q:\n%s", want, jsonStr)
	}
}

func TestSubnetNode_ExportJSON_withChildren(t *testing.T) {
	t.Parallel()
	node := createSubnetNode(netip.MustParsePrefix("192.168.1.0/24"), nil)
	node.Split()

	jsonStr, err := node.ExportJSON()
	if err != nil {
		t.Fatalf("ExportJSON() error = %v", err)
	}

	var exported ExportNode
	if err := json.Unmarshal([]byte(jsonStr), &exported); err != nil {
		t.Fatalf("unmarshal export json: %v", err)
	}

	if len(exported.Children) != 2 {
		t.Fatalf("exported Children = %d, want 2", len(exported.Children))
	}

	// Verify child CIDRs
	if exported.Children[0].CIDR != "192.168.1.0/25" {
		t.Errorf("child[0] CIDR = %q, want %q", exported.Children[0].CIDR, "192.168.1.0/25")
	}
	if exported.Children[1].CIDR != "192.168.1.128/25" {
		t.Errorf("child[1] CIDR = %q, want %q", exported.Children[1].CIDR, "192.168.1.128/25")
	}
}

func TestGetAncestorAtPrefixLength_nilNode(t *testing.T) {
	t.Parallel()
	result := getAncestorAtPrefixLength(nil, 24)
	if result != nil {
		t.Error("getAncestorAtPrefixLength(nil, ...) should return nil")
	}
}

func TestGetAncestorAtPrefixLength_notFound(t *testing.T) {
	t.Parallel()
	// Create node at /26, try to find ancestor at /20 (doesn't exist)
	node := createSubnetNode(netip.MustParsePrefix("192.168.0.0/26"), nil)
	result := getAncestorAtPrefixLength(node, 20)
	if result != nil {
		t.Error("getAncestorAtPrefixLength for non-existent ancestor should return nil")
	}
}

func TestCollectLeaves_nilNode(t *testing.T) {
	t.Parallel()
	var leaves []*SubnetNode
	collectLeaves(nil, &leaves)
	if len(leaves) != 0 {
		t.Errorf("collectLeaves(nil, ...) should not add any leaves, got %d", len(leaves))
	}
}

func TestCollectLeaves_singleNode(t *testing.T) {
	t.Parallel()
	node := createSubnetNode(netip.MustParsePrefix("192.168.0.0/24"), nil)
	var leaves []*SubnetNode
	collectLeaves(node, &leaves)
	if len(leaves) != 1 {
		t.Errorf("collectLeaves on unsplit node should return 1 leaf, got %d", len(leaves))
	}
}

func TestSubnetNode_Divide_shorterPrefixLength(t *testing.T) {
	t.Parallel()
	node := createSubnetNode(netip.MustParsePrefix("192.168.0.0/26"), nil)
	// Try to divide to a Prefix Length shorter than the current one
	node.Divide(24)

	// Node should remain unsplit
	if node.IsSplit {
		t.Error("Divide to a shorter Prefix Length should not split")
	}
}

func TestSubnetNode_Divide_samePrefixLength(t *testing.T) {
	t.Parallel()
	node := createSubnetNode(netip.MustParsePrefix("192.168.0.0/24"), nil)
	node.Divide(24)

	// Node should remain unsplit (already at the target Prefix Length)
	if node.IsSplit {
		t.Error("Divide to the same Prefix Length should not split")
	}
}

func TestSubnetNode_Hosts_largeIPv6(t *testing.T) {
	t.Parallel()
	// /32 IPv6 has 2^96 hosts, which exceeds uint64
	node := createSubnetNode(netip.MustParsePrefix("2001:db8::/32"), nil)
	hosts := node.HostCount()

	// Should return max uint since hosts exceed uint64
	maxUint := ^uint(0)
	if hosts != maxUint {
		t.Errorf("Hosts for /32 IPv6 = %d, want %d (max uint)", hosts, maxUint)
	}
}

func TestToExportNode_recursive(t *testing.T) {
	t.Parallel()
	root := createSubnetNode(netip.MustParsePrefix("192.168.0.0/24"), nil)
	root.Split()
	root.Children[0].Split() // Create nested children

	export := root.toExportNode()

	if len(export.Children) != 2 {
		t.Fatalf("export.Children = %d, want 2", len(export.Children))
	}
	if len(export.Children[0].Children) != 2 {
		t.Fatalf("export.Children[0].Children = %d, want 2", len(export.Children[0].Children))
	}
}

func TestSubnetNode_DeepCopy_basicCopy(t *testing.T) {
	t.Parallel()
	original := createSubnetNode(netip.MustParsePrefix("192.168.1.0/24"), nil)

	copied := original.DeepCopy(nil)

	// Verify copied values match
	if copied.CIDR().String() != original.CIDR().String() {
		t.Errorf("CIDR = %s, want %s", copied.CIDR(), original.CIDR())
	}
	if copied.IsSplit != original.IsSplit {
		t.Errorf("IsSplit = %v, want %v", copied.IsSplit, original.IsSplit)
	}

	// Verify copy is independent
	if copied == original {
		t.Error("DeepCopy returned same pointer, expected independent copy")
	}
}

func TestSubnetNode_DeepCopy_withSplits(t *testing.T) {
	t.Parallel()
	original := createSubnetNode(netip.MustParsePrefix("192.168.0.0/24"), nil)
	original.Split()
	original.Children[0].Split() // Create nested children

	copied := original.DeepCopy(nil)

	// Verify structure matches
	if !copied.IsSplit {
		t.Error("Copied root should be split")
	}
	if len(copied.Children) != 2 {
		t.Fatalf("copied.Children = %d, want 2", len(copied.Children))
	}
	if !copied.Children[0].IsSplit {
		t.Error("Copied first child should be split")
	}
	if len(copied.Children[0].Children) != 2 {
		t.Fatalf("copied.Children[0].Children = %d, want 2", len(copied.Children[0].Children))
	}

	// Verify independence - modifying original doesn't affect copy
	original.Children[1].Split()
	if copied.Children[1].IsSplit {
		t.Error("Modifying original affected the copy")
	}

	// Verify independence - modifying copy doesn't affect original
	copied.Children[0].Children[0].Split()
	if original.Children[0].Children[0].IsSplit {
		t.Error("Modifying copy affected the original")
	}
}

func TestSubnetNode_DeepCopy_parentPointers(t *testing.T) {
	t.Parallel()
	original := createSubnetNode(netip.MustParsePrefix("192.168.0.0/24"), nil)
	original.Split()

	copied := original.DeepCopy(nil)

	// Root should have nil parent
	if copied.Parent != nil {
		t.Error("Copied root should have nil parent")
	}

	// Children should point to copied root, not original
	for i, child := range copied.Children {
		if child.Parent != copied {
			t.Errorf("Child[%d].Parent should point to copied root", i)
		}
		if child.Parent == original {
			t.Errorf("Child[%d].Parent still points to original root", i)
		}
	}
}

func TestSubnetNode_DeepCopy_nil(t *testing.T) {
	t.Parallel()
	var node *SubnetNode

	copied := node.DeepCopy(nil)

	if copied != nil {
		t.Error("DeepCopy of nil should return nil")
	}
}

func TestSubnetNode_DeepCopy_networkValues(t *testing.T) {
	t.Parallel()
	original := createSubnetNode(netip.MustParsePrefix("10.0.0.0/16"), nil)
	original.Split()

	copied := original.DeepCopy(nil)

	// Verify all Network fields are correctly copied
	if copied.FirstHostAddr() != original.FirstHostAddr() {
		t.Errorf("FirstHostAddr = %s, want %s", copied.FirstHostAddr(), original.FirstHostAddr())
	}
	if copied.LastHostAddr() != original.LastHostAddr() {
		t.Errorf("LastHostAddr = %s, want %s", copied.LastHostAddr(), original.LastHostAddr())
	}
	if copied.BroadcastAddr() != original.BroadcastAddr() {
		t.Errorf("BroadcastAddr = %s, want %s", copied.BroadcastAddr(), original.BroadcastAddr())
	}
	if copied.SubnetMask() != original.SubnetMask() {
		t.Errorf("SubnetMask = %s, want %s", copied.SubnetMask(), original.SubnetMask())
	}
	if copied.HostCount() != original.HostCount() {
		t.Errorf("HostCount = %d, want %d", copied.HostCount(), original.HostCount())
	}

	// Verify children's Network values too
	if copied.Children[0].CIDR().String() != original.Children[0].CIDR().String() {
		t.Errorf("Child CIDR = %s, want %s", copied.Children[0].CIDR(), original.Children[0].CIDR())
	}
}
