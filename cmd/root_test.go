package cmd

import (
	"bytes"
	"strings"
	"testing"

	"github.com/JakeTRogers/subnetCalc/formatter"
	"github.com/JakeTRogers/subnetCalc/subnet"
)

func TestPrintNetworkOutput_formats(t *testing.T) {
	t.Parallel()
	// Create a test network
	network, err := subnet.NewNetwork("192.168.1.0/24")
	if err != nil {
		t.Fatalf("Failed to create test network: %v", err)
	}

	t.Run("JSON formatter outputs valid JSON", func(t *testing.T) {
		f := formatter.NewJSONFormatter(true)

		var buf bytes.Buffer
		err := printNetworkOutput(&buf, formatter.FormatJSON, f, network)
		if err != nil {
			t.Fatalf("printNetworkOutput() error = %v", err)
		}
		output := buf.String()

		// Verify it contains expected JSON fields
		if !strings.Contains(output, `"cidr"`) {
			t.Errorf("JSON output should contain 'cidr' field, got: %s", output)
		}
		if !strings.Contains(output, `"192.168.1.0"`) {
			t.Error("JSON output should contain network address")
		}
		if !strings.Contains(output, `"maskBits"`) {
			t.Errorf("JSON output should contain 'maskBits' field, got: %s", output)
		}
	})

	t.Run("Table formatter outputs formatted table", func(t *testing.T) {
		f := formatter.NewTableFormatter(120)

		var buf bytes.Buffer
		err := printNetworkOutput(&buf, formatter.FormatTable, f, network)
		if err != nil {
			t.Fatalf("printNetworkOutput() error = %v", err)
		}
		output := buf.String()

		// Verify it contains expected table content
		if !strings.Contains(output, "192.168.1.0") {
			t.Error("Table output should contain network address")
		}
	})

	t.Run("Network with subnets outputs subnet table", func(t *testing.T) {
		// Create network with subnets
		networkWithSubnets, err := subnet.NewNetwork("192.168.0.0/24")
		if err != nil {
			t.Fatalf("Failed to create test network: %v", err)
		}
		if err := networkWithSubnets.Divide(26); err != nil {
			t.Fatalf("Failed to divide network: %v", err)
		}

		f := formatter.NewTableFormatter(120)

		var buf bytes.Buffer
		err = printNetworkOutput(&buf, formatter.FormatTable, f, networkWithSubnets)
		if err != nil {
			t.Fatalf("printNetworkOutput() error = %v", err)
		}
		subnetsOutput := buf.String()

		// Dividing a /24 into /26 Subnets gives 4 Subnets
		if !strings.Contains(subnetsOutput, "192.168.0.0") {
			t.Error("Subnet output should contain first subnet")
		}
		if !strings.Contains(subnetsOutput, "192.168.0.64") {
			t.Error("Subnet output should contain second subnet")
		}
	})
}

func TestRootCmd_validation(t *testing.T) {
	t.Parallel()
	// Create a fresh command instance for isolated testing
	cmd := NewRootCommand()

	if cmd.Use != "subnetCalc <CIDR>" {
		t.Errorf("cmd.Use = %q, want %q", cmd.Use, "subnetCalc <CIDR>")
	}

	// Check that required flags exist
	flags := []string{"json", "interactive", "prefix-length", "subnet-size", "verbose"}
	for _, flag := range flags {
		if cmd.Flags().Lookup(flag) == nil && cmd.PersistentFlags().Lookup(flag) == nil {
			t.Errorf("Expected flag %q not found", flag)
		}
	}
}

func TestRootCmd_mutuallyExclusiveFlags(t *testing.T) {
	t.Parallel()
	testCmd := NewRootCommand()

	// Set both flags
	var buf bytes.Buffer
	testCmd.SetOut(&buf)
	testCmd.SetErr(&buf)
	testCmd.SetArgs([]string{"192.168.1.0/24", "-i", "-j"})

	// Execute should fail due to mutually exclusive flags
	err := testCmd.Execute()
	if err == nil {
		t.Error("Expected error when using mutually exclusive flags -i and -j together")
	}
}

func TestRootCmd_noArgs(t *testing.T) {
	t.Parallel()
	testCmd := NewRootCommand()

	var buf bytes.Buffer
	testCmd.SetOut(&buf)
	testCmd.SetErr(&buf)
	testCmd.SetArgs([]string{})

	// Execute with no args should show help (not error)
	err := testCmd.Execute()
	if err != nil {
		t.Errorf("Expected no error when no args provided, got: %v", err)
	}

	// Verify help output contains usage information
	output := buf.String()
	if !strings.Contains(output, "subnetCalc <CIDR>") {
		t.Error("Expected help output to contain usage information")
	}
	if !strings.Contains(output, "Examples:") {
		t.Error("Expected help output to contain examples")
	}
}

func TestRootCmd_validCIDR(t *testing.T) {
	t.Parallel()
	testCmd := NewRootCommand()

	var buf bytes.Buffer
	testCmd.SetOut(&buf)
	testCmd.SetErr(&buf)
	testCmd.SetArgs([]string{"192.168.1.0/24"})

	err := testCmd.Execute()
	if err != nil {
		t.Fatalf("Expected no error for valid CIDR, got: %v", err)
	}

	output := buf.String()
	if !strings.Contains(output, "192.168.1.0") {
		t.Error("Output should contain network address")
	}
	if !strings.Contains(output, "Network:") {
		t.Error("Output should contain Network label")
	}
}

func TestRootCmd_invalidCIDR(t *testing.T) {
	t.Parallel()
	testCmd := NewRootCommand()

	var buf bytes.Buffer
	testCmd.SetOut(&buf)
	testCmd.SetErr(&buf)
	testCmd.SetArgs([]string{"invalid-cidr"})

	err := testCmd.Execute()
	if err == nil {
		t.Error("Expected error for invalid CIDR")
	}
	if !strings.Contains(err.Error(), "parsing network") {
		t.Errorf("Expected 'parsing network' in error, got: %v", err)
	}
}

func TestRootCmd_divide(t *testing.T) {
	t.Parallel()
	testCmd := NewRootCommand()

	var buf bytes.Buffer
	testCmd.SetOut(&buf)
	testCmd.SetErr(&buf)
	testCmd.SetArgs([]string{"192.168.0.0/24", "-s", "26"})

	err := testCmd.Execute()
	if err != nil {
		t.Fatalf("Expected no error when dividing, got: %v", err)
	}

	output := buf.String()
	// Dividing a /24 into /26 Subnets gives 4 Subnets
	if !strings.Contains(output, "192.168.0.0") {
		t.Error("Output should contain first subnet")
	}
	if !strings.Contains(output, "192.168.0.64") {
		t.Error("Output should contain second subnet")
	}
	if !strings.Contains(output, "192.168.0.128") {
		t.Error("Output should contain third subnet")
	}
	if !strings.Contains(output, "192.168.0.192") {
		t.Error("Output should contain fourth subnet")
	}
}

func TestRootCmd_invalidDivide(t *testing.T) {
	t.Parallel()
	testCmd := NewRootCommand()

	var buf bytes.Buffer
	testCmd.SetOut(&buf)
	testCmd.SetErr(&buf)
	// A Prefix Length shorter than the Network's is invalid
	testCmd.SetArgs([]string{"192.168.0.0/24", "-s", "16"})

	err := testCmd.Execute()
	if err == nil {
		t.Error("Expected error for a Prefix Length shorter than the Network's")
	}
	if !strings.Contains(err.Error(), "dividing network") {
		t.Errorf("Expected 'dividing network' in error, got: %v", err)
	}
}

func TestRootCmd_jsonOutput(t *testing.T) {
	t.Parallel()
	testCmd := NewRootCommand()

	var buf bytes.Buffer
	testCmd.SetOut(&buf)
	testCmd.SetErr(&buf)
	testCmd.SetArgs([]string{"10.0.0.0/8", "-j"})

	err := testCmd.Execute()
	if err != nil {
		t.Fatalf("Expected no error for JSON output, got: %v", err)
	}

	output := buf.String()
	if !strings.Contains(output, `"cidr"`) {
		t.Error("JSON output should contain 'cidr' field")
	}
	if !strings.Contains(output, `"networkAddr"`) {
		t.Error("JSON output should contain 'networkAddr' field")
	}
	if !strings.Contains(output, `"10.0.0.0"`) {
		t.Error("JSON output should contain network address")
	}
}

func TestRootCmd_jsonWithSubnets(t *testing.T) {
	t.Parallel()
	testCmd := NewRootCommand()

	var buf bytes.Buffer
	testCmd.SetOut(&buf)
	testCmd.SetErr(&buf)
	testCmd.SetArgs([]string{"192.168.0.0/30", "-s", "31", "-j"})

	err := testCmd.Execute()
	if err != nil {
		t.Fatalf("Expected no error for JSON output with subnets, got: %v", err)
	}

	output := buf.String()
	if !strings.Contains(output, `"subnets"`) {
		t.Error("JSON output should contain 'subnets' field")
	}
}

func TestRootCmd_IPv6(t *testing.T) {
	t.Parallel()
	testCmd := NewRootCommand()

	var buf bytes.Buffer
	testCmd.SetOut(&buf)
	testCmd.SetErr(&buf)
	testCmd.SetArgs([]string{"2001:db8::/32"})

	err := testCmd.Execute()
	if err != nil {
		t.Fatalf("Expected no error for IPv6 CIDR, got: %v", err)
	}

	output := buf.String()
	if !strings.Contains(output, "2001:db8::") {
		t.Error("Output should contain IPv6 network address")
	}
}

func TestTerminalWidth_nonFile(t *testing.T) {
	t.Parallel()
	// bytes.Buffer is not an *os.File, so should return fallback
	var buf bytes.Buffer
	width := terminalWidth(&buf, 120)
	if width != 120 {
		t.Errorf("Expected fallback width 120, got %d", width)
	}
}

func TestExecute_usesRootCmd(t *testing.T) {
	// This test verifies Execute() uses the package-level rootCmd
	// We can't easily test this in isolation without affecting global state,
	// but we verify it returns an error type (not calling os.Exit)

	// Save original args and restore after test
	originalArgs := rootCmd.Args
	defer func() { rootCmd.Args = originalArgs }()

	// Temporarily allow any args for this test
	rootCmd.SetArgs([]string{"192.168.1.0/24"})

	var buf bytes.Buffer
	rootCmd.SetOut(&buf)
	rootCmd.SetErr(&buf)

	err := Execute()
	if err != nil {
		t.Errorf("Execute() returned unexpected error: %v", err)
	}
}

// runRoot executes a fresh root command with args and returns its output and error.
func runRoot(t *testing.T, args ...string) (string, error) {
	t.Helper()
	cmd := NewRootCommand()
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return buf.String(), err
}

func TestRootCmd_prefixLengthAlias(t *testing.T) {
	t.Parallel()
	want, err := runRoot(t, "10.0.0.0/24", "-s", "26")
	if err != nil {
		t.Fatalf("-s 26: unexpected error: %v", err)
	}
	if !strings.Contains(want, "10.0.0.192/26") {
		t.Fatalf("-s 26 output does not list the /26 Subnets:\n%s", want)
	}

	for _, args := range [][]string{
		{"10.0.0.0/24", "--prefix-length", "26"},
		{"10.0.0.0/24", "--subnet-size", "26"},
		{"10.0.0.0/24", "--prefix-length", "26", "-s", "26"},
	} {
		got, err := runRoot(t, args...)
		if err != nil {
			t.Errorf("%v: unexpected error: %v", args, err)
			continue
		}
		if got != want {
			t.Errorf("%v: output differs from -s 26\ngot:\n%s\nwant:\n%s", args, got, want)
		}
	}
}

func TestRootCmd_prefixLengthConflict(t *testing.T) {
	t.Parallel()
	_, err := runRoot(t, "10.0.0.0/24", "--prefix-length", "26", "-s", "27")
	if err == nil {
		t.Fatal("expected an error when --prefix-length and --subnet-size differ")
	}
	for _, s := range []string{"--prefix-length", "--subnet-size", "26", "27"} {
		if !strings.Contains(err.Error(), s) {
			t.Errorf("error %q should mention %q", err, s)
		}
	}
}

func TestRootCmd_prefixLengthJSON(t *testing.T) {
	t.Parallel()
	want, err := runRoot(t, "2001:db8::/48", "--subnet-size", "50", "--json")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	got, err := runRoot(t, "2001:db8::/48", "--prefix-length", "50", "--json")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != want {
		t.Errorf("--prefix-length JSON differs from --subnet-size\ngot:\n%s\nwant:\n%s", got, want)
	}
}
