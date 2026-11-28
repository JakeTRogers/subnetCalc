package formatter

import (
	"encoding/json"
	"math/big"
	"strings"
	"testing"

	"github.com/JakeTRogers/subnetCalc/subnet"
)

func TestNew_formatterTypes(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		cfg      Config
		wantType string
	}{
		{
			name:     "JSON format",
			cfg:      Config{Format: FormatJSON, PrettyPrint: true},
			wantType: "*formatter.JSONFormatter",
		},
		{
			name:     "Table format",
			cfg:      Config{Format: FormatTable, Width: 120},
			wantType: "*formatter.TableFormatter",
		},
		{
			name:     "Text format",
			cfg:      Config{Format: FormatText},
			wantType: "*formatter.TextFormatter",
		},
		{
			name:     "Default config",
			cfg:      DefaultConfig(),
			wantType: "*formatter.TableFormatter",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := New(tt.cfg)
			if f == nil {
				t.Fatal("New() returned nil")
			}

			// Verify formatter type by checking interface implementation
			switch tt.cfg.Format {
			case FormatJSON:
				if _, ok := f.(*JSONFormatter); !ok {
					t.Errorf("Expected JSONFormatter for JSON format")
				}
			case FormatTable:
				if _, ok := f.(*TableFormatter); !ok {
					t.Errorf("Expected TableFormatter for Table format")
				}
			case FormatText:
				if _, ok := f.(*TextFormatter); !ok {
					t.Errorf("Expected TextFormatter for Text format")
				}
			}
		})
	}
}

func TestDefaultConfig_values(t *testing.T) {
	t.Parallel()
	cfg := DefaultConfig()

	if cfg.Format != FormatTable {
		t.Errorf("Default format should be Table, got %v", cfg.Format)
	}
	if cfg.Width != 120 {
		t.Errorf("Default width should be 120, got %d", cfg.Width)
	}
	if !cfg.PrettyPrint {
		t.Error("Default PrettyPrint should be true")
	}
}

func TestJSONFormatter_FormatNetwork_variations(t *testing.T) {
	t.Parallel()
	n, err := subnet.NewNetwork("192.168.1.0/24")
	if err != nil {
		t.Fatalf("Failed to create network: %v", err)
	}

	tests := []struct {
		name       string
		indent     bool
		wantFields []string
	}{
		{
			name:       "With indentation",
			indent:     true,
			wantFields: []string{"cidr", "firstIP", "lastIP", "networkAddr", "broadcastAddr", "subnetMask", "maskBits", "maxHosts"},
		},
		{
			name:       "Without indentation",
			indent:     false,
			wantFields: []string{"cidr", "firstIP", "lastIP"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := NewJSONFormatter(tt.indent)
			output, err := f.FormatNetwork(n)
			if err != nil {
				t.Fatalf("FormatNetwork() error = %v", err)
			}

			var result map[string]any
			if err := json.Unmarshal([]byte(output), &result); err != nil {
				t.Errorf("Output is not valid JSON: %v", err)
			}

			for _, field := range tt.wantFields {
				if _, exists := result[field]; !exists {
					t.Errorf("Missing field: %s", field)
				}
			}

			if tt.indent && !strings.Contains(output, "\n") {
				t.Error("Expected indented output to contain newlines")
			}
		})
	}
}

func TestJSONFormatter_FormatSubnets_divided(t *testing.T) {
	t.Parallel()
	n, err := subnet.NewNetwork("192.168.1.0/24")
	if err != nil {
		t.Fatalf("Failed to create network: %v", err)
	}
	if err := n.Divide(26); err != nil {
		t.Fatalf("Failed to divide network: %v", err)
	}

	f := NewJSONFormatter(true)
	output, err := f.FormatSubnets(n)
	if err != nil {
		t.Fatalf("FormatSubnets() error = %v", err)
	}

	var result map[string]any
	if err := json.Unmarshal([]byte(output), &result); err != nil {
		t.Errorf("Output is not valid JSON: %v", err)
	}

	subnets, exists := result["subnets"]
	if !exists {
		t.Error("Missing 'subnets' field")
	}

	subnetSlice, ok := subnets.([]any)
	if !ok {
		t.Error("'subnets' should be an array")
	}

	if len(subnetSlice) != 4 {
		t.Errorf("Expected 4 subnets, got %d", len(subnetSlice))
	}
}

func TestTableFormatter_FormatNetwork_content(t *testing.T) {
	t.Parallel()
	n, err := subnet.NewNetwork("192.168.1.0/24")
	if err != nil {
		t.Fatalf("Failed to create network: %v", err)
	}

	f := NewTableFormatter(120)
	output, err := f.FormatNetwork(n)
	if err != nil {
		t.Fatalf("FormatNetwork() error = %v", err)
	}

	expectedStrings := []string{
		"Network:",
		"192.168.1.0/24",
		"Host Range:",
		"Broadcast Address:",
		"Subnet Mask:",
		"Host Count:",
	}

	for _, expected := range expectedStrings {
		if !strings.Contains(output, expected) {
			t.Errorf("Expected output to contain '%s'", expected)
		}
	}
}

func TestTableFormatter_FormatSubnets_content(t *testing.T) {
	t.Parallel()
	n, err := subnet.NewNetwork("192.168.1.0/24")
	if err != nil {
		t.Fatalf("Failed to create network: %v", err)
	}
	if err := n.Divide(26); err != nil {
		t.Fatalf("Failed to divide network: %v", err)
	}

	f := NewTableFormatter(120)
	output, err := f.FormatSubnets(n)
	if err != nil {
		t.Fatalf("FormatSubnets() error = %v", err)
	}

	expectedStrings := []string{
		"192.168.1.0/24",
		"contains",
		"/26",
		"subnets",
		"Subnet",
		"Subnet Mask",
		"Host Range",
		"Host Count",
	}

	for _, expected := range expectedStrings {
		if !strings.Contains(output, expected) {
			t.Errorf("Expected output to contain '%s'", expected)
		}
	}
}

func TestTableFormatter_FormatSubnets_empty(t *testing.T) {
	t.Parallel()
	n, err := subnet.NewNetwork("192.168.1.0/24")
	if err != nil {
		t.Fatalf("Failed to create network: %v", err)
	}

	f := NewTableFormatter(120)
	output, err := f.FormatSubnets(n)
	if err != nil {
		t.Fatalf("FormatSubnets() error = %v", err)
	}

	if output != "" {
		t.Errorf("Expected empty output for network without subnets, got: %s", output)
	}
}

func TestTextFormatter_FormatNetwork_content(t *testing.T) {
	t.Parallel()
	n, err := subnet.NewNetwork("10.0.0.0/8")
	if err != nil {
		t.Fatalf("Failed to create network: %v", err)
	}

	f := NewTextFormatter()
	output, err := f.FormatNetwork(n)
	if err != nil {
		t.Fatalf("FormatNetwork() error = %v", err)
	}

	expectedStrings := []string{
		"Network:",
		"10.0.0.0/8",
		"Host Range:",
		"Host Count:",
	}

	for _, expected := range expectedStrings {
		if !strings.Contains(output, expected) {
			t.Errorf("Expected output to contain '%s'", expected)
		}
	}
}

func TestTextFormatter_FormatSubnets_content(t *testing.T) {
	t.Parallel()
	n, err := subnet.NewNetwork("192.168.1.0/24")
	if err != nil {
		t.Fatalf("Failed to create network: %v", err)
	}
	if err := n.Divide(26); err != nil {
		t.Fatalf("Failed to divide network: %v", err)
	}

	f := NewTextFormatter()
	output, err := f.FormatSubnets(n)
	if err != nil {
		t.Fatalf("FormatSubnets() error = %v", err)
	}

	if !strings.Contains(output, "Subnets (4 total)") {
		t.Error("Expected output to contain subnet count")
	}

	if !strings.Contains(output, "192.168.1.") {
		t.Error("Expected output to contain subnet CIDRs")
	}
}

func TestToNetworkInfo_conversion(t *testing.T) {
	t.Parallel()
	n, err := subnet.NewNetwork("192.168.1.0/24")
	if err != nil {
		t.Fatalf("Failed to create network: %v", err)
	}

	info := ToNetworkInfo(n)

	if info.CIDR != "192.168.1.0/24" {
		t.Errorf("CIDR = %v, want 192.168.1.0/24", info.CIDR)
	}
	if info.NetworkAddr != "192.168.1.0" {
		t.Errorf("NetworkAddr = %v, want 192.168.1.0", info.NetworkAddr)
	}
	if info.BroadcastAddr != "192.168.1.255" {
		t.Errorf("BroadcastAddr = %v, want 192.168.1.255", info.BroadcastAddr)
	}
	if info.PrefixLength != 24 {
		t.Errorf("PrefixLength = %v, want 24", info.PrefixLength)
	}
	if info.HostCount != "254" {
		t.Errorf("HostCount = %v, want 254", info.HostCount)
	}
}

func TestToSubnetInfo_conversion(t *testing.T) {
	t.Parallel()
	n, err := subnet.NewNetwork("192.168.1.0/26")
	if err != nil {
		t.Fatalf("Failed to create network: %v", err)
	}

	info := ToSubnetInfo(n)

	if info.CIDR != "192.168.1.0/26" {
		t.Errorf("CIDR = %v, want 192.168.1.0/26", info.CIDR)
	}
	if info.SubnetMask != "255.255.255.192" {
		t.Errorf("SubnetMask = %v, want 255.255.255.192", info.SubnetMask)
	}
	if info.HostCount != "62" {
		t.Errorf("Hosts = %v, want 62", info.HostCount)
	}
}

func TestToSubnetInfoSlice_conversion(t *testing.T) {
	t.Parallel()
	n, err := subnet.NewNetwork("192.168.1.0/24")
	if err != nil {
		t.Fatalf("Failed to create network: %v", err)
	}
	if err := n.Divide(26); err != nil {
		t.Fatalf("Failed to divide network: %v", err)
	}

	infos := ToSubnetInfoSlice(n.Subnets)

	if len(infos) != 4 {
		t.Errorf("Expected 4 subnet infos, got %d", len(infos))
	}

	if infos[0].CIDR != "192.168.1.0/26" {
		t.Errorf("First subnet CIDR = %v, want 192.168.1.0/26", infos[0].CIDR)
	}
	if infos[3].CIDR != "192.168.1.192/26" {
		t.Errorf("Last subnet CIDR = %v, want 192.168.1.192/26", infos[3].CIDR)
	}
}

func TestExtractPrefix_variations(t *testing.T) {
	t.Parallel()
	tests := []struct {
		cidr string
		want string
	}{
		{"192.168.1.0/24", "24"},
		{"10.0.0.0/8", "8"},
		{"2001:db8::/64", "64"},
		{"invalid", ""},
	}

	for _, tt := range tests {
		got := extractPrefix(tt.cidr)
		if got != tt.want {
			t.Errorf("extractPrefix(%s) = %v, want %v", tt.cidr, got, tt.want)
		}
	}
}

func TestFormatter_interfaceCompliance(t *testing.T) {
	t.Parallel()
	var _ Formatter = (*JSONFormatter)(nil)
	var _ Formatter = (*TableFormatter)(nil)
	var _ Formatter = (*TextFormatter)(nil)
}

func TestJSONFormatter_FormatNetwork_largeIPv6(t *testing.T) {
	t.Parallel()
	n, err := subnet.NewNetwork("2001:db8::/32")
	if err != nil {
		t.Fatalf("Failed to create network: %v", err)
	}

	f := NewJSONFormatter(true)
	output, err := f.FormatNetwork(n)
	if err != nil {
		t.Fatalf("FormatNetwork() error = %v", err)
	}

	// JSON escapes > as \u003e
	if !strings.Contains(output, "2^") || !strings.Contains(output, "maxHosts") {
		t.Error("Expected IPv6 network to show capped host count")
	}

	// Parse JSON to verify actual value
	var result map[string]any
	if err := json.Unmarshal([]byte(output), &result); err != nil {
		t.Fatalf("Failed to parse JSON: %v", err)
	}

	maxHosts, ok := result["maxHosts"].(string)
	if !ok {
		t.Fatal("maxHosts should be a string")
	}
	if !strings.HasPrefix(maxHosts, ">2^") {
		t.Errorf("Expected maxHosts to start with '>2^', got %s", maxHosts)
	}
}

func TestFormatHostCount_variations(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		hostCount *big.Int
		want      string
	}{
		{
			name:      "Small number",
			hostCount: big.NewInt(254),
			want:      "254",
		},
		{
			name:      "Thousands",
			hostCount: big.NewInt(65534),
			want:      "65,534",
		},
		{
			name:      "Millions",
			hostCount: big.NewInt(16777214),
			want:      "16,777,214",
		},
		{
			name:      "Zero",
			hostCount: big.NewInt(0),
			want:      "0",
		},
		{
			name:      "Nil",
			hostCount: nil,
			want:      "0",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := FormatHostCount(tt.hostCount)
			if got != tt.want {
				t.Errorf("FormatHostCount() = %v, want %v", got, tt.want)
			}
		})
	}

	// Test large IPv6 number
	t.Run("Large IPv6 number", func(t *testing.T) {
		// 2^64
		largeNum := new(big.Int).Exp(big.NewInt(2), big.NewInt(64), nil)
		got := FormatHostCount(largeNum)
		if got != ">2^64" {
			t.Errorf("FormatHostCount(2^64) = %v, want >2^64", got)
		}
	})
}

func TestFormatNumber_variations(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		input uint
		want  string
	}{
		{"Zero", 0, "0"},
		{"Single digit", 5, "5"},
		{"Two digits", 42, "42"},
		{"Three digits", 999, "999"},
		{"Four digits", 1234, "1,234"},
		{"Five digits", 12345, "12,345"},
		{"Six digits", 123456, "123,456"},
		{"Seven digits", 1234567, "1,234,567"},
		{"Eight digits", 12345678, "12,345,678"},
		{"Nine digits", 123456789, "123,456,789"},
		{"Large number", 4294967295, "4,294,967,295"},
		{"One thousand", 1000, "1,000"},
		{"One million", 1000000, "1,000,000"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := FormatNumber(tt.input)
			if got != tt.want {
				t.Errorf("FormatNumber(%d) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func BenchmarkJSONFormatter(b *testing.B) {
	n, _ := subnet.NewNetwork("10.0.0.0/8")
	_ = n.Divide(16)
	f := NewJSONFormatter(true)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = f.FormatSubnets(n)
	}
}

func BenchmarkTableFormatter(b *testing.B) {
	n, _ := subnet.NewNetwork("192.168.1.0/24")
	_ = n.Divide(26)
	f := NewTableFormatter(120)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = f.FormatSubnets(n)
	}
}

func TestJSONFormatter_FormatSubnets_broadcastAddr(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		cidr          string
		prefixLength  int
		wantFirstIP   string
		wantLastIP    string
		wantHostCount string
		wantBroadcast string // empty means the broadcastAddr key is absent
	}{
		{name: "IPv4 /30 keeps broadcastAddr", cidr: "10.0.0.0/30", prefixLength: 31, wantFirstIP: "10.0.0.1", wantLastIP: "10.0.0.2", wantHostCount: "2", wantBroadcast: "10.0.0.3"},
		{name: "IPv4 /31 omits broadcastAddr", cidr: "10.0.0.0/31", prefixLength: 32, wantFirstIP: "10.0.0.0", wantLastIP: "10.0.0.1", wantHostCount: "2"},
		{name: "IPv6 /64 omits broadcastAddr", cidr: "2001:db8::/64", prefixLength: 65, wantFirstIP: "2001:db8::1", wantLastIP: "2001:db8::ffff:ffff:ffff:ffff", wantHostCount: "18,446,744,073,709,551,615"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			n, err := subnet.NewNetwork(tt.cidr)
			if err != nil {
				t.Fatalf("NewNetwork() error = %v", err)
			}
			if err := n.Divide(tt.prefixLength); err != nil {
				t.Fatalf("Divide() error = %v", err)
			}

			output, err := NewJSONFormatter(true).FormatSubnets(n)
			if err != nil {
				t.Fatalf("FormatSubnets() error = %v", err)
			}
			var result struct {
				FirstIP  string           `json:"firstIP"`
				LastIP   string           `json:"lastIP"`
				MaxHosts string           `json:"maxHosts"`
				Subnets  []map[string]any `json:"subnets"`
			}
			if err := json.Unmarshal([]byte(output), &result); err != nil {
				t.Fatalf("Output is not valid JSON: %v", err)
			}
			var raw map[string]any
			if err := json.Unmarshal([]byte(output), &raw); err != nil {
				t.Fatalf("Output is not valid JSON: %v", err)
			}

			if result.FirstIP != tt.wantFirstIP || result.LastIP != tt.wantLastIP {
				t.Errorf("host range = %s - %s, want %s - %s", result.FirstIP, result.LastIP, tt.wantFirstIP, tt.wantLastIP)
			}
			if result.MaxHosts != tt.wantHostCount {
				t.Errorf("maxHosts = %s, want %s", result.MaxHosts, tt.wantHostCount)
			}
			got, exists := raw["broadcastAddr"]
			switch {
			case tt.wantBroadcast == "" && exists:
				t.Errorf("broadcastAddr = %v, want key absent", got)
			case tt.wantBroadcast != "" && got != tt.wantBroadcast:
				t.Errorf("broadcastAddr = %v, want %s", got, tt.wantBroadcast)
			}
			for i, s := range result.Subnets {
				if _, exists := s["broadcastAddr"]; exists {
					t.Errorf("subnets[%d] has broadcastAddr %v, want key absent", i, s["broadcastAddr"])
				}
			}
			if strings.Contains(output, "invalid IP") {
				t.Errorf("output contains %q:\n%s", "invalid IP", output)
			}
		})
	}
}

func TestFormatNetworkSummary_broadcastAddr(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		cidr          string
		wantRange     string
		wantBroadcast string // empty means no Broadcast Address line
	}{
		{name: "IPv4 /30 shows address", cidr: "10.0.0.0/30", wantRange: "10.0.0.1 - 10.0.0.2", wantBroadcast: "10.0.0.3"},
		{name: "IPv4 /31 shows dash", cidr: "10.0.0.0/31", wantRange: "10.0.0.0 - 10.0.0.1", wantBroadcast: "—"},
		{name: "IPv4 /32 shows dash", cidr: "10.0.0.1/32", wantRange: "10.0.0.1 - 10.0.0.1", wantBroadcast: "—"},
		{name: "IPv6 /126 hides line", cidr: "2001:db8::/126", wantRange: "2001:db8::1 - 2001:db8::3"},
		{name: "IPv6 /128 hides line", cidr: "2001:db8::/128", wantRange: "2001:db8:: - 2001:db8::"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			n, err := subnet.NewNetwork(tt.cidr)
			if err != nil {
				t.Fatalf("NewNetwork() error = %v", err)
			}
			for _, f := range []Formatter{NewTableFormatter(120), NewTextFormatter()} {
				output, err := f.FormatNetwork(n)
				if err != nil {
					t.Fatalf("FormatNetwork() error = %v", err)
				}
				if !strings.Contains(output, tt.wantRange) {
					t.Errorf("%T output missing host range %q:\n%s", f, tt.wantRange, output)
				}
				hasLine := strings.Contains(output, "Broadcast Address:")
				if tt.wantBroadcast == "" {
					if hasLine {
						t.Errorf("%T output has a Broadcast Address line, want none:\n%s", f, output)
					}
				} else if !hasLine || !strings.Contains(output, "Broadcast Address: "+tt.wantBroadcast) {
					t.Errorf("%T output missing Broadcast Address %q:\n%s", f, tt.wantBroadcast, output)
				}
				if strings.Contains(output, "invalid IP") {
					t.Errorf("%T output contains %q:\n%s", f, "invalid IP", output)
				}
			}
		})
	}
}

func TestTableFormatter_FormatSubnets_pointToPoint(t *testing.T) {
	t.Parallel()
	n, err := subnet.NewNetwork("10.0.0.0/29")
	if err != nil {
		t.Fatalf("NewNetwork() error = %v", err)
	}
	if err := n.Divide(31); err != nil {
		t.Fatalf("Divide() error = %v", err)
	}

	output, err := NewTableFormatter(120).FormatSubnets(n)
	if err != nil {
		t.Fatalf("FormatSubnets() error = %v", err)
	}

	lines := strings.Split(output, "\n")
	for _, want := range []string{"10.0.0.0 - 10.0.0.1", "10.0.0.2 - 10.0.0.3", "10.0.0.4 - 10.0.0.5", "10.0.0.6 - 10.0.0.7"} {
		var row string
		for _, l := range lines {
			if strings.Contains(l, want) {
				row = l
			}
		}
		if row == "" {
			t.Errorf("no row with host range %q:\n%s", want, output)
			continue
		}
		if fields := strings.Fields(row); !strings.Contains(row, "—") || fields[len(fields)-2] != "2" {
			t.Errorf("row %q: want Broadcast — and Hosts 2", row)
		}
	}
	if !strings.Contains(output, "Broadcast") {
		t.Errorf("IPv4 table lost its Broadcast column:\n%s", output)
	}
	if strings.Contains(output, "invalid IP") {
		t.Errorf("output contains %q:\n%s", "invalid IP", output)
	}
}

func TestTableFormatter_FormatSubnets_IPv6NoBroadcastColumn(t *testing.T) {
	t.Parallel()
	n, err := subnet.NewNetwork("2001:db8::/125")
	if err != nil {
		t.Fatalf("NewNetwork() error = %v", err)
	}
	if err := n.Divide(127); err != nil {
		t.Fatalf("Divide() error = %v", err)
	}

	output, err := NewTableFormatter(120).FormatSubnets(n)
	if err != nil {
		t.Fatalf("FormatSubnets() error = %v", err)
	}
	if strings.Contains(output, "Broadcast") {
		t.Errorf("IPv6 table has a Broadcast column:\n%s", output)
	}
	if !strings.Contains(output, "2001:db8::2 - 2001:db8::3") {
		t.Errorf("missing host range for 2001:db8::2/127:\n%s", output)
	}
	if strings.Contains(output, "invalid IP") {
		t.Errorf("output contains %q:\n%s", "invalid IP", output)
	}
}
