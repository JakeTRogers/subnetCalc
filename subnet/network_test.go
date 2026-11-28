package subnet

import (
	"math/big"
	"net/netip"
	"testing"
)

func TestNewNetwork_variations(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name             string
		cidr             string
		wantErr          bool
		wantNetworkAddr  string
		wantBroadcast    string
		wantFirstIP      string
		wantLastIP       string
		wantPrefixLength int
	}{
		{
			name:             "IPv4 /24",
			cidr:             "192.168.1.0/24",
			wantNetworkAddr:  "192.168.1.0",
			wantBroadcast:    "192.168.1.255",
			wantFirstIP:      "192.168.1.1",
			wantLastIP:       "192.168.1.254",
			wantPrefixLength: 24,
		},
		{
			name:             "IPv4 /16",
			cidr:             "10.0.0.0/16",
			wantNetworkAddr:  "10.0.0.0",
			wantBroadcast:    "10.0.255.255",
			wantFirstIP:      "10.0.0.1",
			wantLastIP:       "10.0.255.254",
			wantPrefixLength: 16,
		},
		{
			name:             "IPv4 /8",
			cidr:             "10.0.0.0/8",
			wantNetworkAddr:  "10.0.0.0",
			wantBroadcast:    "10.255.255.255",
			wantFirstIP:      "10.0.0.1",
			wantLastIP:       "10.255.255.254",
			wantPrefixLength: 8,
		},
		{
			name:             "IPv4 normalized input",
			cidr:             "192.168.1.100/24",
			wantNetworkAddr:  "192.168.1.0",
			wantBroadcast:    "192.168.1.255",
			wantFirstIP:      "192.168.1.1",
			wantLastIP:       "192.168.1.254",
			wantPrefixLength: 24,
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
			if n.FirstHostAddr.String() != tt.wantFirstIP {
				t.Errorf("FirstHostAddr = %v, want %v", n.FirstHostAddr, tt.wantFirstIP)
			}
			if n.LastHostAddr.String() != tt.wantLastIP {
				t.Errorf("LastHostAddr = %v, want %v", n.LastHostAddr, tt.wantLastIP)
			}
			if n.PrefixLength != tt.wantPrefixLength {
				t.Errorf("PrefixLength = %v, want %v", n.PrefixLength, tt.wantPrefixLength)
			}
		})
	}
}

func TestNetwork_Divide_variations(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name         string
		cidr         string
		prefixLength int
		wantErr      bool
		wantCount    int
		wantFirstIP  string
		wantLastIP   string
	}{
		{
			name:         "Divide /24 into /26",
			cidr:         "192.168.1.0/24",
			prefixLength: 26,
			wantCount:    4,
			wantFirstIP:  "192.168.1.0",
			wantLastIP:   "192.168.1.192",
		},
		{
			name:         "Divide /16 into /24",
			cidr:         "10.0.0.0/16",
			prefixLength: 24,
			wantCount:    256,
			wantFirstIP:  "10.0.0.0",
			wantLastIP:   "10.0.255.0",
		},
		{
			name:         "Invalid: target smaller than network",
			cidr:         "192.168.1.0/24",
			prefixLength: 16,
			wantErr:      true,
		},
		{
			name:         "Invalid: target equals network",
			cidr:         "192.168.1.0/24",
			prefixLength: 24,
			wantErr:      true,
		},
		{
			name:         "Invalid: would generate too many subnets",
			cidr:         "0.0.0.0/0",
			prefixLength: 31,
			wantErr:      true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			n, err := NewNetwork(tt.cidr)
			if err != nil {
				t.Fatalf("NewNetwork() error = %v", err)
			}

			err = n.Divide(tt.prefixLength)
			if (err != nil) != tt.wantErr {
				t.Errorf("Divide() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if tt.wantErr {
				return
			}

			if len(n.Subnets) != tt.wantCount {
				t.Errorf("Divide() created %d subnets, want %d", len(n.Subnets), tt.wantCount)
			}

			if n.Subnets[0].NetworkAddr.String() != tt.wantFirstIP {
				t.Errorf("First subnet NetworkAddr = %v, want %v", n.Subnets[0].NetworkAddr, tt.wantFirstIP)
			}

			if n.Subnets[len(n.Subnets)-1].NetworkAddr.String() != tt.wantLastIP {
				t.Errorf("Last subnet NetworkAddr = %v, want %v", n.Subnets[len(n.Subnets)-1].NetworkAddr, tt.wantLastIP)
			}

			// Verify each Subnet has the target Prefix Length
			for i, subnet := range n.Subnets {
				if subnet.PrefixLength != tt.prefixLength {
					t.Errorf("Subnet %d PrefixLength = %d, want %d", i, subnet.PrefixLength, tt.prefixLength)
				}
			}
		})
	}
}

func TestCalculateHostCount_variations(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name         string
		addrBits     int
		prefixLength int
		want         *big.Int
	}{
		{
			name:         "/24 network",
			addrBits:     32,
			prefixLength: 24,
			want:         big.NewInt(254),
		},
		{
			name:         "/16 network",
			addrBits:     32,
			prefixLength: 16,
			want:         big.NewInt(65534),
		},
		{
			name:         "/8 network",
			addrBits:     32,
			prefixLength: 8,
			want:         big.NewInt(16777214),
		},
		{
			name:         "/30 network",
			addrBits:     32,
			prefixLength: 30,
			want:         big.NewInt(2),
		},
		{
			name:         "/32 network",
			addrBits:     32,
			prefixLength: 32,
			want:         big.NewInt(1),
		},
		{
			name:         "/31 network",
			addrBits:     32,
			prefixLength: 31,
			want:         big.NewInt(2),
		},
		{
			name:         "IPv6 /126 network",
			addrBits:     128,
			prefixLength: 126,
			want:         big.NewInt(3),
		},
		{
			name:         "IPv6 /127 network",
			addrBits:     128,
			prefixLength: 127,
			want:         big.NewInt(2),
		},
		{
			name:         "IPv6 /128 network",
			addrBits:     128,
			prefixLength: 128,
			want:         big.NewInt(1),
		},
		{
			name:         "invalid mask longer than address",
			addrBits:     32,
			prefixLength: 33,
			want:         big.NewInt(0),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := CalculateHostCount(tt.addrBits, tt.prefixLength)
			if got.Cmp(tt.want) != 0 {
				t.Errorf("CalculateHostCount(%d, %d) = %v, want %v", tt.addrBits, tt.prefixLength, got, tt.want)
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

func TestCalculateLastAddr_variations(t *testing.T) {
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
			got := CalculateLastAddr(networkAddr, subnetMask)
			if got.String() != tt.want {
				t.Errorf("CalculateLastAddr() = %v, want %v", got, tt.want)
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
		if n.PrefixLength != 24 {
			t.Errorf("PrefixLength = %v, want 24", n.PrefixLength)
		}
	})

	t.Run("Divide", func(t *testing.T) {
		n, _ := NewNetwork("192.168.1.0/24")
		err := n.Divide(26)
		if err != nil {
			t.Fatalf("Divide() error = %v", err)
		}
		if len(n.Subnets) != 4 {
			t.Errorf("Divide() created %d subnets, want 4", len(n.Subnets))
		}
	})
}

func BenchmarkNewNetwork(b *testing.B) {
	for i := 0; i < b.N; i++ {
		_, _ = NewNetwork("192.168.1.0/24")
	}
}

func BenchmarkDivide(b *testing.B) {
	for i := 0; i < b.N; i++ {
		n, _ := NewNetwork("10.0.0.0/8")
		_ = n.Divide(16)
	}
}

func TestNewNetworkFromPrefix_hostAddresses(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		cidr          string
		wantFirstIP   string
		wantLastIP    string
		wantHostCount string
		wantBroadcast string // empty means the Network has no Broadcast Address
	}{
		{name: "IPv4 /30", cidr: "10.0.0.0/30", wantFirstIP: "10.0.0.1", wantLastIP: "10.0.0.2", wantHostCount: "2", wantBroadcast: "10.0.0.3"},
		{name: "IPv4 /31", cidr: "10.0.0.0/31", wantFirstIP: "10.0.0.0", wantLastIP: "10.0.0.1", wantHostCount: "2"},
		{name: "IPv4 /32", cidr: "10.0.0.1/32", wantFirstIP: "10.0.0.1", wantLastIP: "10.0.0.1", wantHostCount: "1"},
		{name: "IPv6 /64", cidr: "2001:db8::/64", wantFirstIP: "2001:db8::1", wantLastIP: "2001:db8::ffff:ffff:ffff:ffff", wantHostCount: "18446744073709551615"},
		{name: "IPv6 /126", cidr: "2001:db8::/126", wantFirstIP: "2001:db8::1", wantLastIP: "2001:db8::3", wantHostCount: "3"},
		{name: "IPv6 /127", cidr: "2001:db8::/127", wantFirstIP: "2001:db8::", wantLastIP: "2001:db8::1", wantHostCount: "2"},
		{name: "IPv6 /128", cidr: "2001:db8::5/128", wantFirstIP: "2001:db8::5", wantLastIP: "2001:db8::5", wantHostCount: "1"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			n := NewNetworkFromPrefix(netip.MustParsePrefix(tt.cidr))

			if got := n.FirstHostAddr.String(); got != tt.wantFirstIP {
				t.Errorf("FirstHostAddr = %s, want %s", got, tt.wantFirstIP)
			}
			if got := n.LastHostAddr.String(); got != tt.wantLastIP {
				t.Errorf("LastHostAddr = %s, want %s", got, tt.wantLastIP)
			}
			if got := n.HostCount.String(); got != tt.wantHostCount {
				t.Errorf("HostCount = %s, want %s", got, tt.wantHostCount)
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

func TestNetwork_Divide_contiguousSmallPrefixes(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name         string
		cidr         string
		prefixLength int
		want         []string
	}{
		{name: "IPv4 /29 into /31", cidr: "10.0.0.0/29", prefixLength: 31, want: []string{"10.0.0.0/31", "10.0.0.2/31", "10.0.0.4/31", "10.0.0.6/31"}},
		{name: "IPv4 /30 into /32", cidr: "10.0.0.0/30", prefixLength: 32, want: []string{"10.0.0.0/32", "10.0.0.1/32", "10.0.0.2/32", "10.0.0.3/32"}},
		{name: "IPv4 top of space into /32", cidr: "255.255.255.254/31", prefixLength: 32, want: []string{"255.255.255.254/32", "255.255.255.255/32"}},
		{name: "IPv6 /62 into /64", cidr: "2001:db8::/62", prefixLength: 64, want: []string{"2001:db8::/64", "2001:db8:0:1::/64", "2001:db8:0:2::/64", "2001:db8:0:3::/64"}},
		{name: "IPv6 /125 into /127", cidr: "2001:db8::/125", prefixLength: 127, want: []string{"2001:db8::/127", "2001:db8::2/127", "2001:db8::4/127", "2001:db8::6/127"}},
		{name: "IPv6 /126 into /128", cidr: "2001:db8::/126", prefixLength: 128, want: []string{"2001:db8::/128", "2001:db8::1/128", "2001:db8::2/128", "2001:db8::3/128"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			n, err := NewNetwork(tt.cidr)
			if err != nil {
				t.Fatalf("NewNetwork() error = %v", err)
			}
			if err := n.Divide(tt.prefixLength); err != nil {
				t.Fatalf("Divide() error = %v", err)
			}
			if len(n.Subnets) != len(tt.want) {
				t.Fatalf("Divide() created %d subnets, want %d", len(n.Subnets), len(tt.want))
			}
			for i, s := range n.Subnets {
				if got := s.CIDR.String(); got != tt.want[i] {
					t.Errorf("Subnets[%d] = %s, want %s", i, got, tt.want[i])
				}
			}
		})
	}
}

func TestCheckSubnetLimit_variations(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name               string
		prefixLength       int
		targetPrefixLength int
		wantErr            string
	}{
		{"within limit", 24, 26, ""},
		{"at largest count under limit", 8, 27, ""},
		{"over limit", 8, 30, "dividing would generate 4194304 subnets (limit 1000000)"},
		{"count overflows int64", 64, 128, "dividing would generate 2^64 subnets (limit 1000000)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := CheckSubnetLimit(tt.prefixLength, tt.targetPrefixLength)
			switch {
			case tt.wantErr == "" && err != nil:
				t.Errorf("CheckSubnetLimit(%d, %d) error = %v, want nil", tt.prefixLength, tt.targetPrefixLength, err)
			case tt.wantErr != "" && (err == nil || err.Error() != tt.wantErr):
				t.Errorf("CheckSubnetLimit(%d, %d) error = %v, want %q", tt.prefixLength, tt.targetPrefixLength, err, tt.wantErr)
			}
		})
	}
}
