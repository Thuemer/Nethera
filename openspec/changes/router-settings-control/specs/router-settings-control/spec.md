## ADDED Requirements

### Requirement: Actual settings and safe commands
The system SHALL expose actual router settings and capabilities, accept only explicitly changed supported fields with a fresh matching revision, and reject stale, cross-router, malformed or expired commands. It MUST NOT replay legacy database defaults or retained commands on installation/reconnect.

#### Scenario: First connection
- **WHEN** the settings worker connects to an existing router
- **THEN** it reports the existing state without applying database defaults

#### Scenario: Concurrent edit
- **WHEN** a command references an older router revision
- **THEN** it is rejected without modifying UCI

### Requirement: Everyday router and network controls
The system SHALL apply and verify router name, operating mode, automatic-update policy, LAN address, gateway override, managed guest network and extra metrics. It SHALL request required uplink/guest credentials and preserve unrelated configuration, DNS controls, schedules and priority.

#### Scenario: Repeater
- **WHEN** the user selects repeater mode with valid uplink credentials on supported hardware
- **THEN** a managed STA provides the WAN uplink while the Nethera LAN remains available

#### Scenario: Bridge
- **WHEN** bridge mode is applied and confirmed on supported hardware
- **THEN** the wired uplink joins the LAN bridge, upstream DHCP provides management/client addressing, and filtering/priority paths remain enforced

#### Scenario: Guest network
- **WHEN** the guest network is enabled with valid credentials
- **THEN** guests receive DHCP/DNS and internet access while access to the main LAN and router administration is denied

#### Scenario: Additional metrics
- **WHEN** extra metrics are enabled
- **THEN** the dashboard receives real CPU, memory and uptime data from the worker

### Requirement: Confirmation and recovery
Connectivity-changing settings SHALL require explicit confirmation and automatically roll back when unconfirmed or operational readback fails. Recovery MUST survive worker restart and router reboot and MUST preserve unrelated concurrent changes.

#### Scenario: Lost connection
- **WHEN** a LAN or mode change is not confirmed within its deadline
- **THEN** the router restores the prior owned changes and reports rolled back

#### Scenario: Failed application
- **WHEN** UCI validation or runtime activation fails
- **THEN** the previous configuration is restored and the dashboard reports an error rather than success

### Requirement: Explicit automatic firmware maintenance
Automatic firmware updates SHALL be disabled unless explicitly enabled, use the official validated owut path in a documented maintenance window, preserve Nethera state, and expose maintenance results. Tests MUST NOT flash firmware.

#### Scenario: Disabled policy
- **WHEN** automatic updates are off
- **THEN** no firmware upgrade command is executed

#### Scenario: Opt-in maintenance
- **WHEN** automatic updates are enabled, the clock is synchronized and the maintenance window is due
- **THEN** at most one validated upgrade job starts for that day and its status is reported

### Requirement: Credential handling and truthful status
The system SHALL distinguish saved/requested, applying, awaiting confirmation, confirmed, failed, expired and rolled-back states. Passwords MUST NOT appear in readback, database, process arguments, errors or logs.

#### Scenario: Password edit
- **WHEN** a WLAN password is submitted
- **THEN** it is sent only in a transient authorized command and protected router staging, with no password returned in telemetry

### Requirement: Additional actual-state details and WLAN visibility
The dashboard SHALL display reported hardware, firmware, timezone, LAN mask, WAN state/address/protocol and DHCP state/lease. Missing information SHALL remain explicitly unavailable. Main-LAN AP visibility changes SHALL use the existing revision/confirmation/rollback mechanism without changing encryption or other APs. Older agents that do not report visibility SHALL not receive unsupported visibility commands. The requested Nethera name SHALL be an explicit change, never a fabricated actual-state value.

#### Scenario: Older worker
- **WHEN** readback lacks WLAN visibility or hardware fields
- **THEN** the visibility control is disabled, missing information is marked unavailable, and ordinary edits remain possible

### Requirement: Austrian dashboard timestamps
The dashboard SHALL interpret legacy offset-free Cloud telemetry as UTC and display instants in Europe/Vienna independent of browser timezone. Offset-bearing timestamps MUST retain their instant. Summer/winter transitions SHALL follow timezone rules, not a fixed hour adjustment. Schedule wall-clock inputs and stored router settings SHALL remain unchanged.

#### Scenario: Winter time in a foreign browser timezone
- **WHEN** the Cloud reports 2026-11-29T15:05:00 without an offset
- **THEN** the dashboard displays 16:05 Austrian time even when the browser runs in UTC or a US timezone

### Requirement: Priority follows the actual routed uplink
Routed priority SHALL select the kernel default route and verify its device against active netifd interfaces, without assuming a logical WAN name. The worker SHALL reassess topology during regular reconciliation and preserve other configuration. Equal-cost or multipath ambiguity SHALL fail explicitly rather than confirming unsupported multi-uplink shaping.

#### Scenario: Wireless internet instead of wired WAN
- **WHEN** a WLAN STA supplies the active default route and the wired WAN is down
- **THEN** priority uses the WLAN L3 device and confirms actual queue and rule readback

### Requirement: Automatic bidirectional bandwidth by default
Unconfigured routers SHALL use automatic upload and download adaptation without requiring ISP speeds. Existing explicit manual/off preferences SHALL be preserved. Users SHALL switch to manual bounds under advanced settings. Automatic confirmation SHALL require a fresh matching ACK, active adaptive upload and download, supported worker and valid actual directional queue rates; legacy download-only ACKs SHALL NOT confirm automatic operation. The UI SHALL distinguish adaptive rule rates from measured ISP capacity. Device filters SHALL read Online and start enabled, with an explicit way to include offline devices.

#### Scenario: Switch from manual to automatic
- **WHEN** automatic is saved with a preferred device
- **THEN** both directional rate controllers adapt within technical bounds and only verified readback confirms the mode

#### Scenario: Legacy router
- **WHEN** automatic mode is desired but the worker lacks bidirectional readback
- **THEN** the dashboard requests a router update instead of claiming automatic confirmation

#### Scenario: Mutually exclusive device filters and manual handover
- **WHEN** the user selects Alle Geräte or Online
- **THEN** only the selected button is highlighted, Online is the initial selection, and a global filter is not duplicated beside search
- **AND** fresh confirmed automatic directional rates prefill the advanced fields for a later explicit manual save, without presenting technical ceilings as measured rates

### Requirement: Reload preserves dashboard navigation
The authenticated shell SHALL restore only allowlisted screens from URL state. Protection SHALL additionally restore its selected subtab. Selecting a screen SHALL update the URL before asynchronous rendering, including Account. The existing authentication flow SHALL remain unchanged.

#### Scenario: Reload protection priority
- **WHEN** the user opens Schutz → Priorität and reloads the browser
- **THEN** Schutz → Priorität remains selected rather than Dashboard
