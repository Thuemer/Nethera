## Why

Dashboard website blocks can be bypassed when Safari uses Private Relay or a client sends DNS outside the router. Installing Nethera must supply the filtering rules automatically, independent of private browsing mode.

## What Changes

- Add automatic DNS enforcement for filtered clients and IPv4/IPv6.
- Advertise an actively filtered network using Apple's Private Relay and Mozilla's DNS canaries; reject common encrypted-DNS bypass endpoints for protected clients.
- Keep existing DNS, time and priority agents and unrelated firewall settings intact through an independently installable guard.
- Report guard application errors and document the remaining limits of arbitrary VPN/DoH tunnels.

## Capabilities

### New Capabilities
- `website-dns-enforcement`: Automatic enforcement and network filtering signals while dashboard website filters are active.

### Modified Capabilities

None.

## Impact

Router Go agent, owned DNS/firewall files, companion OpenWrt service and installation instructions. No database migration or cloud deployment is required for router enforcement. Filter canaries disable Private Relay network-wide while any website filter is active, without broadening the actual per-device website restrictions.
