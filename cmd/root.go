package cmd

import (
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/JakeTRogers/subnetCalc/formatter"
	"github.com/JakeTRogers/subnetCalc/logger"
	"github.com/JakeTRogers/subnetCalc/subnet"
	"github.com/JakeTRogers/subnetCalc/tui"
)

var version = "v1.1.10"

// rootCmd is the package-level command instance used by Execute().
// Tests should use NewRootCommand() for isolated instances.
var rootCmd *cobra.Command

// NewRootCommand creates and returns a new root command instance.
// This constructor enables test isolation by providing fresh command instances.
func NewRootCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:          "subnetCalc <CIDR>",
		Version:      version,
		Short:        "calculate subnet",
		SilenceUsage: true,
		Long: `subnetCalc is a CLI application to calculate the properties of a Network given in CIDR notation. It
will return the Network, Host Range, Broadcast Address, Subnet Mask, and Host Count.

subnetCalc can also divide a Supernet into all Subnets of a target Prefix Length. It then lists them in
either table or JSON format.

Examples:
  # Get Network information for a CIDR:
  subnetCalc 10.12.34.56/19

  # Get Network information for a CIDR and divide it into /18 Subnets:
  subnetCalc 10.12.0.0/16 --prefix-length 18

  # Divide a Network into /26 Subnets and print the output in JSON format:
  subnetCalc 192.168.10.0/24 --prefix-length 26 --json

  # Launch interactive TUI to split and join Subnets:
  subnetCalc 10.0.0.0/8 --interactive

  # Launch interactive TUI with the Network already divided into /24 Subnets:
  subnetCalc 192.168.0.0/16 --prefix-length 24 --interactive
`,

		PersistentPreRun: func(cmd *cobra.Command, args []string) {
			verboseCount, err := cmd.Flags().GetCount("verbose")
			if err != nil {
				log := logger.GetLogger()
				log.Error().Err(err).Msg("failed to read verbose flag")
				return
			}
			logger.SetLogLevel(verboseCount)
		},
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			log := logger.GetLogger()

			// If no arguments are provided, print help and exit cleanly.
			if len(args) == 0 {
				return cmd.Help()
			}

			out := cmd.OutOrStdout()

			// Retrieve flag values from command instance (not package-level variables)
			interactive, _ := cmd.Flags().GetBool("interactive")
			prefixLength, divide, err := prefixLengthFlag(cmd)
			if err != nil {
				return err
			}

			log.Debug().Str("cidr", args[0]).Bool("interactive", interactive).Int("prefix_length", prefixLength).Msg("processing input")
			if interactive {
				// A Prefix Length of 0 tells the TUI not to divide the Network.
				log.Warn().Str("cidr", args[0]).Int("prefix_length", prefixLength).Msg("entering interactive mode, logging disabled")
				logger.Disable()
				return tui.Run(args[0], prefixLength)
			}

			// Use the subnet package to calculate network details
			n, err := subnet.NewNetwork(args[0])
			if err != nil {
				return fmt.Errorf("parsing network: %w", err)
			}
			log.Info().Str("cidr", n.CIDR.String()).Int("prefix_length", n.PrefixLength).Msg("network parsed successfully")

			// If a Prefix Length is given, divide the Supernet into Subnets of that Prefix Length.
			if divide {
				if err := n.Divide(prefixLength); err != nil {
					return fmt.Errorf("dividing network: %w", err)
				}
				log.Info().Int("prefix_length", prefixLength).Int("subnet_count", len(n.Subnets)).Msg("network divided")
			}

			// print the network details in the requested format
			cfg := formatter.DefaultConfig()
			if cmd.Flags().Changed("json") {
				cfg.Format = formatter.FormatJSON
			} else {
				cfg.Width = terminalWidth(out, cfg.Width)
			}

			f := formatter.New(cfg)
			return printNetworkOutput(out, cfg.Format, f, n)
		},
	}

	// Register flags on the command instance
	cmd.SetVersionTemplate("subnetCalc {{.Version}}\n")
	cmd.Flags().BoolP("json", "j", false, "output information for the requested CIDR in json format")
	cmd.Flags().BoolP("interactive", "i", false, "launch interactive TUI to split and join Subnets")
	cmd.Flags().Int(prefixLengthFlagName, 0, "Prefix Length of the Subnets to divide the Network into")
	cmd.Flags().IntP(subnetSizeFlagName, "s", 0, "alias of --"+prefixLengthFlagName)
	cmd.PersistentFlags().CountP("verbose", "v", "increase verbosity")
	cmd.MarkFlagsMutuallyExclusive("interactive", "json")

	return cmd
}

const (
	prefixLengthFlagName = "prefix-length"
	subnetSizeFlagName   = "subnet-size" // alias of prefixLengthFlagName, kept for compatibility
)

// prefixLengthFlag returns the Prefix Length given by --prefix-length or its
// alias --subnet-size (-s), and whether either flag was set. Setting both is
// accepted only when they agree.
func prefixLengthFlag(cmd *cobra.Command) (int, bool, error) {
	flags := cmd.Flags()
	prefixLength, _ := flags.GetInt(prefixLengthFlagName)
	subnetSize, _ := flags.GetInt(subnetSizeFlagName)
	prefixSet := flags.Changed(prefixLengthFlagName)
	sizeSet := flags.Changed(subnetSizeFlagName)

	switch {
	case prefixSet && sizeSet && prefixLength != subnetSize:
		return 0, false, fmt.Errorf("--%s %d and --%s %d disagree; pass only one",
			prefixLengthFlagName, prefixLength, subnetSizeFlagName, subnetSize)
	case prefixSet:
		return prefixLength, true, nil
	case sizeSet:
		return subnetSize, true, nil
	default:
		return 0, false, nil
	}
}

// printNetworkOutput writes formatted network information to the provided writer.
// For JSON format, it outputs a single JSON object containing the network and any subnets.
// For other formats, it outputs the network summary followed by a subnet table if present.
func printNetworkOutput(w io.Writer, format formatter.OutputFormat, f formatter.Formatter, n subnet.Network) error {
	// JSON output is represented as a single object (with optional subnets included).
	if format == formatter.FormatJSON {
		output, err := f.FormatSubnets(n)
		if err != nil {
			return fmt.Errorf("formatting network as JSON: %w", err)
		}
		_, err = fmt.Fprintln(w, output)
		return err
	}

	networkInfo, err := f.FormatNetwork(n)
	if err != nil {
		return fmt.Errorf("formatting network info: %w", err)
	}
	if _, err := io.WriteString(w, networkInfo); err != nil {
		return err
	}

	if len(n.Subnets) == 0 {
		return nil
	}

	subnetsOutput, err := f.FormatSubnets(n)
	if err != nil {
		return fmt.Errorf("formatting subnets: %w", err)
	}
	_, err = fmt.Fprintln(w, subnetsOutput)
	return err
}

func terminalWidth(out io.Writer, fallback int) int {
	f, ok := out.(*os.File)
	if !ok {
		return fallback
	}
	fd := int(f.Fd())
	if !term.IsTerminal(fd) {
		return fallback
	}
	w, _, err := term.GetSize(fd)
	if err != nil || w <= 0 {
		return fallback
	}
	return w
}

// Execute runs the root command and returns any error.
// The caller (main.go) is responsible for handling the error and exiting.
func Execute() error {
	return rootCmd.Execute()
}

func init() {
	rootCmd = NewRootCommand()
}
