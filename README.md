# subnetCalc

## Description

This is a Go CLI utility (built with [Cobra](https://github.com/spf13/cobra)) to calculate network information from a CIDR.

It can also divide a Supernet (the Network you give it) into all Subnets of a target Prefix Length and render the result either as a styled table or JSON. There is also an optional interactive TUI for splitting and joining Subnets.

IPv4 is the primary target. IPv6 works for basic calculations/output, but deeper functionality (especially around dividing into very many Subnets) is intentionally limited.

## Usage

`subnetCalc <ip address>/<prefix length>`

### Flags

- `--prefix-length` — divide the input Network into Subnets of this Prefix Length
- `--subnet-size`, `-s` — alias of `--prefix-length`; if both are given, they must match
- `--json`, `-j` — output JSON
- `--interactive`, `-i` — launch the interactive TUI (mutually exclusive with `--json`)
- `--verbose`, `-v` — increase verbosity (repeat for more)

### Interactive TUI Key Bindings

When using `--interactive` mode:

- `↑/k` — move cursor up
- `↓/j` — move cursor down
- `←/h` — scroll split columns left
- `→/l` — scroll split columns right
- `pgup` — page up through rows
- `pgdn` — page down through rows
- `s` — split the selected Subnet in half
- `x` — join the selected Subnet with its sibling
- `u` — undo last split/join operation
- `r` — redo last undone operation
- `e` — export tree as JSON
- `c` — copy JSON to clipboard
- `?` — toggle help display
- `q` — quit

## Examples

### List /12 Subnets Contained in a /8 Network Using the Interactive TUI

![svg](/assets/demo_interactive-mode.svg)

### Get Network Information for a /19 Network

`subnetCalc 10.12.34.56/19`

```text
               Network: 10.12.32.0/19
            Host Range: 10.12.32.1 - 10.12.63.254
     Broadcast Address: 10.12.63.255
           Subnet Mask: 255.255.224.0
            Host Count: 8,190
```

### List /27 Subnets Contained in a /25 Network

`subnetCalc 192.168.10.0/25 --prefix-length 27`

```text
               Network: 192.168.10.0/25
            Host Range: 192.168.10.1 - 192.168.10.126
     Broadcast Address: 192.168.10.127
           Subnet Mask: 255.255.255.128
            Host Count: 126

  192.168.10.0/25 contains 4 /27 subnets:
╭──────────────────────────────────────────────────────────────────────────────────────────────────╮
│ #   Subnet              Subnet Mask     Host Range                    Broadcast       Host Count │
│1   192.168.10.0/27     255.255.255.224 192.168.10.1 - 192.168.10.30  192.168.10.31   30          │
│2   192.168.10.32/27    255.255.255.224 192.168.10.33 - 192.168.10.62 192.168.10.63   30          │
│3   192.168.10.64/27    255.255.255.224 192.168.10.65 - 192.168.10.94 192.168.10.95   30          │
│4   192.168.10.96/27    255.255.255.224 192.168.10.97 - 192.168.10.126192.168.10.127  30          │
╰──────────────────────────────────────────────────────────────────────────────────────────────────╯
```

### List /20 Subnets Contained in a /19 Network in JSON Format

`subnetCalc 10.12.34.56/19 --prefix-length 20 --json`

```json
{
  "cidr": "10.12.32.0/19",
  "firstIP": "10.12.32.1",
  "lastIP": "10.12.63.254",
  "networkAddr": "10.12.32.0",
  "broadcastAddr": "10.12.63.255",
  "subnetMask": "255.255.224.0",
  "maskBits": 19,
  "maxHosts": "8,190",
  "subnets": [
    {
      "cidr": "10.12.32.0/20",
      "firstIP": "10.12.32.1",
      "lastIP": "10.12.47.254",
      "networkAddr": "10.12.32.0",
      "broadcastAddr": "10.12.47.255",
      "subnetMask": "255.255.240.0",
      "maskBits": 20,
      "maxHosts": "4,094"
    },
    {
      "cidr": "10.12.48.0/20",
      "firstIP": "10.12.48.1",
      "lastIP": "10.12.63.254",
      "networkAddr": "10.12.48.0",
      "broadcastAddr": "10.12.63.255",
      "subnetMask": "255.255.240.0",
      "maskBits": 20,
      "maxHosts": "4,094"
    }
  ]
}
```

## Notes / Limitations

- `--prefix-length` will refuse to divide a Network into an extremely large number of Subnets (currently capped at 1,000,000) to avoid accidental OOM/hangs.
- Host Addresses follow RFC 3021 and RFC 6164: both addresses of a `/31` or `/127` are Host Addresses, and a `/32` or `/128` is its one Host Address. IPv4 `/31` and `/32` show no Broadcast Address (`—`), and IPv6 output has no Broadcast Address at all (the `broadcastAddr` JSON key is omitted).
- JSON keys keep their original names: `firstIP` and `lastIP` are the Host Range, `maskBits` is the Prefix Length, and `maxHosts` is the Host Count.

## Feedback

Bug reports, feature requests, and pull requests are welcome but may not be responded to in an even remotely timely manner.
