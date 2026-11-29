## ADDED Requirements

### Requirement: Automatic filtered-client DNS enforcement
The router SHALL redirect LAN TCP/UDP DNS to its resolver and reject standard encrypted DNS on port 853 for clients with active dashboard website filters, for IPv4 and IPv6. It SHALL reject known dedicated encrypted-DNS endpoints without blocking arbitrary HTTPS.

#### Scenario: Per-device website filter
- **WHEN** only a child's device has blocked domains
- **THEN** DNS forwarding protection applies to that MAC and other devices retain ordinary website connectivity

#### Scenario: Network filter
- **WHEN** a network website filter or AdBlock is enabled
- **THEN** enforcement applies to LAN clients and does not intercept router-originated DNS or WAN ingress

### Requirement: Filtered-network browser signals
The router SHALL return negative DNS responses for Apple's Private Relay hostnames and Mozilla's canary while any website filter is active, regardless of normal or private browsing mode. The dashboard SHALL explain the network-wide relay effect.

#### Scenario: Safari relay discovery
- **WHEN** a device resolves mask.icloud.com or mask-h2.icloud.com in the filtered network
- **THEN** the router returns NXDOMAIN or NODATA for A, AAAA and HTTPS queries without a timeout

### Requirement: Safe lifecycle and truthful status
The router SHALL validate generated rules, report failures, preserve unrelated router settings and the last valid state, and remove only owned enforcement when filters are disabled.

#### Scenario: Removed final filter
- **WHEN** the desired state has no active website filters or AdBlock
- **THEN** the guard's DNS and firewall includes are removed without removing other rules

#### Scenario: Existing router upgrade
- **WHEN** the guard companion is installed alongside a verified older agent
- **THEN** it follows saved dashboard state without replacing the DNS/time agent or the priority worker and records local health

#### Scenario: Invalid rules
- **WHEN** syntax validation or reload fails
- **THEN** the last valid includes are restored and the failure is reported rather than acknowledged as applied

### Requirement: Proactive website address enforcement
The router SHALL resolve saved network/device website domains and their www hostnames independently of client DNS and enforce IPv4/IPv6 destination restrictions for the selected scope. Removing or changing domains SHALL remove addresses belonging only to the previous list on the next reconciliation. The product SHALL disclose that shared server IPs can affect other websites.

#### Scenario: Private Safari uses ODoH
- **WHEN** a protected client learned the blocked website's resolved destination through private DNS or its cache
- **THEN** a direct connection to that destination is rejected without requiring a client DNS query

#### Scenario: Rule removal
- **WHEN** a domain is removed from an active list
- **THEN** addresses retained only for that removed domain are cleared during the next reconciliation

#### Scenario: Unprotected client
- **WHEN** only a child's device has a website address restriction
- **THEN** another device can still connect to that same destination
