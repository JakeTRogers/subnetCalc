package subnet

import (
	"math/big"
	"net/netip"
	"testing"
)

func TestNewNetwork_variations(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name            string
		cidr            string
		wantErr         bool
		wantNetworkAddr string
		wantBroadcast   string
		wantFirstIP     string
		wantLastIP      string
		wantMaskBits    int
	}{
		{
			name:            "IPv4 /24",
			cidr:            "192.168.1.0/24",
			wantNetworkAddr: "192.168.1.0",
			wantBroadcast:   "192.168.1.255",
			wantFirstIP:     "192.168.1.1",
			wantLastIP:      "192.168.1.254",
			wantMaskBits:    24,
		},
		{
			name:            "IPv4 /16",
			cidr:            "10.0.0.0/16",
			wantNetworkAddr: "10.0.0.0",
			wantBroadcast:   "10.0.255.255",
			wantFirstIP:     "10.0.0.1",
			wantLastIP:      "10.0.255.254",
			wantMaskBits:    16,
		},
		{
			name:            "IPv4 /8",
			cidr:            "10.0.0.0/8",
			wantNetworkAddr: "10.0.0.0",
			wantBroadcast:   "10.255.255.255",
			wantFirstIP:     "10.0.0.1",
			wantLastIP:      "10.255.255.254",
			wantMaskBits:    8,
		},
		{
			name:            "IPv4 normalized input",
			cidr:            "192.168.1.100/24",
			wantNetworkAddr: "192.168.1.0",
			wantBroadcast:   "192.168.1.255",
			wantFirstIP:     "192.168.1.1",
			wantLastIP:      "192.168.1.254",
			wantMaskBits:    24,
		},
		{
			name:    "Invalid CIDR",
			cidr:    "invalid",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			n, err := NewNetwork(tt.cidr)
			if (err != nil) != tt.wantErr {
				t.Errorf("NewNetwork() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if tt.wantErr {
				return
			}

			if n.NetworkAddr.String() != tt.wantNetworkAddr {
				t.Errorf("NetworkAddr = %v, want %v", n.NetworkAddr, tt.wantNetworkAddr)
			}
			if n.BroadcastAddr.String() != tt.wantBroadcast {
				t.Errorf("BroadcastAddr = %v, want %v", n.BroadcastAddr, tt.wantBroadcast)
			}
			if n.FirstHostIP.String() != tt.wantFirstIP {
				t.Errorf("FirstHostIP = %v, want %v", n.FirstHostIP, tt.wantFirstIP)
			}
			if n.LastHostIP.String() != tt.wantLastIP {
				t.Errorf("LastHostIP = %v, want %v", n.LastHostIP, tt.wantLastIP)
			}
			if n.MaskBits != tt.wantMaskBits {
				t.Errorf("MaskBits = %v, want %v", n.MaskBits, tt.wantMaskBits)
			}
		})
	}
}

func TestNetwork_Split(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		cidr        string
		targetBits  int
		wantErr     bool
		wantCount   int
		wantFirstIP string
		wantLastIP  string
	}{
		{
			name:        "Split /24 into /26",
			cidr:        "192.168.1.0/24",
			targetBits:  26,
			wantCount:   4,
			wantFirstIP: "192.168.1.0",
			wantLastIP:  "192.168.1.192",
		},
		{
			name:        "Split /16 into /24",
			cidr:        "10.0.0.0/16",
			targetBits:  24,
			wantCount:   256,
			wantFirstIP: "10.0.0.0",
			wantLastIP:  "10.0.255.0",
		},
		{
			name:       "Invalid: target smaller than network",
			cidr:       "192.168.1.0/24",
			targetBits: 16,
			wantErr:    true,
		},
		{
			name:       "Invalid: target equals network",
			cidr:       "192.168.1.0/24",
			targetBits: 24,
			wantErr:    true,
		},
		{
			name:       "Invalid: would generate too many subnets",
			cidr:       "0.0.0.0/0",
			targetBits: 31,
			wantErr:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			n, err := NewNetwork(tt.cidr)
			if err != nil {
				t.Fatalf("NewNetwork() error = %v", err)
			}

			err = n.Split(tt.targetBits)
			if (err != nil) != tt.wantErr {
				t.Errorf("Split() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if tt.wantErr {
				return
			}

			if len(n.Subnets) != tt.wantCount {
				t.Errorf("Split() created %d subnets, want %d", len(n.Subnets), tt.wantCount)
			}

			if n.Subnets[0].NetworkAddr.String() != tt.wantFirstIP {
				t.Errorf("First subnet NetworkAddr = %v, want %v", n.Subnets[0].NetworkAddr, tt.wantFirstIP)
			}

			if n.Subnets[len(n.Subnets)-1].NetworkAddr.String() != tt.wantLastIP {
				t.Errorf("Last subnet NetworkAddr = %v, want %v", n.Subnets[len(n.Subnets)-1].NetworkAddr, tt.wantLastIP)
			}

			// Verify each subnet has correct mask bits
			for i, subnet := range n.Subnets {
				if subnet.MaskBits != tt.targetBits {
					t.Errorf("Subnet %d MaskBits = %d, want %d", i, subnet.MaskBits, tt.targetBits)
				}
			}
		})
	}
}

func TestCalculateMaxHosts_variations(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		addrBits int
		maskBits int
		want     *big.Int
	}{
		{
			name:     "/24 network",
			addrBits: 32,
			maskBits: 24,
			want:     big.NewInt(254),
		},
		{
			name:     "/16 network",
			addrBits: 32,
			maskBits: 16,
			want:     big.NewInt(65534),
		},
		{
			name:     "/8 network",
			addrBits: 32,
			maskBits: 8,
			want:     big.NewInt(16777214),
		},
		{
			name:     "/30 network",
			addrBits: 32,
			maskBits: 30,
			want:     big.NewInt(2),
		},
		{
			name:     "/32 network",
			addrBits: 32,
			maskBits: 32,
			want:     big.NewInt(1),
		},
		{
			name:     "/31 network",
			addrBits: 32,
			maskBits: 31,
			want:     big.NewInt(2),
		},
		{
			name:     "IPv6 /126 network",
			addrBits: 128,
			maskBits: 126,
			want:     big.NewInt(3),
		},
		{
			name:     "IPv6 /127 network",
			addrBits: 128,
			maskBits: 127,
			want:     big.NewInt(2),
		},
		{
			name:     "IPv6 /128 network",
			addrBits: 128,
			maskBits: 128,
			want:     big.NewInt(1),
		},
		{
			name:     "invalid mask longer than address",
			addrBits: 32,
			maskBits: 33,
			want:     big.NewInt(0),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := CalculateMaxHosts(tt.addrBits, tt.maskBits)
			if got.Cmp(tt.want) != 0 {
				t.Errorf("CalculateMaxHosts(%d, %d) = %v, want %v", tt.addrBits, tt.maskBits, got, tt.want)
			}
		})
	}
}

func TestCalculateSubnetMask_IPv4(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		maskBits int
		addrBits int
		want     string
	}{
		{
			name:     "/24 IPv4",
			maskBits: 24,
			addrBits: 32,
			want:     "255.255.255.0",
		},
		{
			name:     "/16 IPv4",
			maskBits: 16,
			addrBits: 32,
			want:     "255.255.0.0",
		},
		{
			name:     "/8 IPv4",
			maskBits: 8,
			addrBits: 32,
			want:     "255.0.0.0",
		},
		{
			name:     "/26 IPv4",
			maskBits: 26,
			addrBits: 32,
			want:     "255.255.255.192",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := CalculateSubnetMask(tt.maskBits, tt.addrBits)
			if got.String() != tt.want {
				t.Errorf("CalculateSubnetMask(%d, %d) = %v, want %v", tt.maskBits, tt.addrBits, got, tt.want)
			}
		})
	}
}

func TestCalculateBroadcastAddr_variations(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		networkAddr string
		subnetMask  string
		want        string
	}{
		{
			name:        "/24 network",
			networkAddr: "192.168.1.0",
			subnetMask:  "255.255.255.0",
			want:        "192.168.1.255",
		},
		{
			name:        "/16 network",
			networkAddr: "10.0.0.0",
			subnetMask:  "255.255.0.0",
			want:        "10.0.255.255",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			networkAddr := netip.MustParseAddr(tt.networkAddr)
			subnetMask := netip.MustParseAddr(tt.subnetMask)
			got := CalculateBroadcastAddr(networkAddr, subnetMask)
			if got.String() != tt.want {
				t.Errorf("CalculateBroadcastAddr() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestNetwork_methods(t *testing.T) {
	t.Parallel()
	t.Run("NewNetwork", func(t *testing.T) {
		n, err := NewNetwork("192.168.1.0/24")
		if err != nil {
			t.Fatalf("NewNetwork() error = %v", err)
		}
		if n.MaskBits != 24 {
			t.Errorf("MaskBits = %v, want 24", n.MaskBits)
		}
	})

	t.Run("Split", func(t *testing.T) {
		n, _ := NewNetwork("192.168.1.0/24")
		err := n.Split(26)
		if err != nil {
			t.Fatalf("Split() error = %v", err)
		}
		if len(n.Subnets) != 4 {
			t.Errorf("Split() created %d subnets, want 4", len(n.Subnets))
		}
	})
}

func BenchmarkNewNetwork(b *testing.B) {
	for i := 0; i < b.N; i++ {
		_, _ = NewNetwork("192.168.1.0/24")
	}
}

func BenchmarkSplit(b *testing.B) {
	for i := 0; i < b.N; i++ {
		n, _ := NewNetwork("10.0.0.0/8")
		_ = n.Split(16)
	}
}

func TestNewNetworkFromPrefix_hostAddresses(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		cidr          string
		wantFirstIP   string
		wantLastIP    string
		wantMaxHosts  string
		wantBroadcast string // empty means the Network has no Broadcast Address
	}{
		{name: "IPv4 /30", cidr: "10.0.0.0/30", wantFirstIP: "10.0.0.1", wantLastIP: "10.0.0.2", wantMaxHosts: "2", wantBroadcast: "10.0.0.3"},
		{name: "IPv4 /31", cidr: "10.0.0.0/31", wantFirstIP: "10.0.0.0", wantLastIP: "10.0.0.1", wantMaxHosts: "2"},
		{name: "IPv4 /32", cidr: "10.0.0.1/32", wantFirstIP: "10.0.0.1", wantLastIP: "10.0.0.1", wantMaxHosts: "1"},
		{name: "IPv6 /64", cidr: "2001:db8::/64", wantFirstIP: "2001:db8::1", wantLastIP: "2001:db8::ffff:ffff:ffff:ffff", wantMaxHosts: "18446744073709551615"},
		{name: "IPv6 /126", cidr: "2001:db8::/126", wantFirstIP: "2001:db8::1", wantLastIP: "2001:db8::3", wantMaxHosts: "3"},
		{name: "IPv6 /127", cidr: "2001:db8::/127", wantFirstIP: "2001:db8::", wantLastIP: "2001:db8::1", wantMaxHosts: "2"},
		{name: "IPv6 /128", cidr: "2001:db8::5/128", wantFirstIP: "2001:db8::5", wantLastIP: "2001:db8::5", wantMaxHosts: "1"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			n := NewNetworkFromPrefix(netip.MustParsePrefix(tt.cidr))

			if got := n.FirstHostIP.String(); got != tt.wantFirstIP {
				t.Errorf("FirstHostIP = %s, want %s", got, tt.wantFirstIP)
			}
			if got := n.LastHostIP.String(); got != tt.wantLastIP {
				t.Errorf("LastHostIP = %s, want %s", got, tt.wantLastIP)
			}
			if got := n.MaxHosts.String(); got != tt.wantMaxHosts {
				t.Errorf("MaxHosts = %s, want %s", got, tt.wantMaxHosts)
			}
			if tt.wantBroadcast == "" {
				if n.BroadcastAddr.IsValid() {
					t.Errorf("BroadcastAddr = %s, want none", n.BroadcastAddr)
				}
				return
			}
			if got := n.BroadcastAddr.String(); got != tt.wantBroadcast {
				t.Errorf("BroadcastAddr = %s, want %s", got, tt.wantBroadcast)
			}
		})
	}
}

func TestNetwork_Split_contiguousSmallPrefixes(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		cidr       string
		targetBits int
		want       []string
	}{
		{name: "IPv4 /29 into /31", cidr: "10.0.0.0/29", targetBits: 31, want: []string{"10.0.0.0/31", "10.0.0.2/31", "10.0.0.4/31", "10.0.0.6/31"}},
		{name: "IPv4 /30 into /32", cidr: "10.0.0.0/30", targetBits: 32, want: []string{"10.0.0.0/32", "10.0.0.1/32", "10.0.0.2/32", "10.0.0.3/32"}},
		{name: "IPv4 top of space into /32", cidr: "255.255.255.254/31", targetBits: 32, want: []string{"255.255.255.254/32", "255.255.255.255/32"}},
		{name: "IPv6 /62 into /64", cidr: "2001:db8::/62", targetBits: 64, want: []string{"2001:db8::/64", "2001:db8:0:1::/64", "2001:db8:0:2::/64", "2001:db8:0:3::/64"}},
		{name: "IPv6 /125 into /127", cidr: "2001:db8::/125", targetBits: 127, want: []string{"2001:db8::/127", "2001:db8::2/127", "2001:db8::4/127", "2001:db8::6/127"}},
		{name: "IPv6 /126 into /128", cidr: "2001:db8::/126", targetBits: 128, want: []string{"2001:db8::/128", "2001:db8::1/128", "2001:db8::2/128", "2001:db8::3/128"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			n, err := NewNetwork(tt.cidr)
			if err != nil {
				t.Fatalf("NewNetwork() error = %v", err)
			}
			if err := n.Split(tt.targetBits); err != nil {
				t.Fatalf("Split() error = %v", err)
			}
			if len(n.Subnets) != len(tt.want) {
				t.Fatalf("Split() created %d subnets, want %d", len(n.Subnets), len(tt.want))
			}
			for i, s := range n.Subnets {
				if got := s.CIDR.String(); got != tt.want[i] {
					t.Errorf("Subnets[%d] = %s, want %s", i, got, tt.want[i])
				}
			}
		})
	}
}
