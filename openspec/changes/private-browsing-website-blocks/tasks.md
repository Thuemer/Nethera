## 1. Router enforcement

- [x] 1.1 Generate scoped IPv4/IPv6 DNS redirect and encrypted-DNS rejection rules plus browser canaries.
- [x] 1.2 Add validated application, restoration on failure, health reporting and guard-only service for existing routers.
- [x] 1.3 Integrate guard application in new agent DNS acknowledgements and provide installation/rollback instructions.

## 2. Verification and delivery

- [x] 2.1 Test active/inactive scope, syntax, actual DNS responses, failures and existing agent regressions.
- [x] 2.2 Install the companion on the authorized test router with backup/rollback and verify existing configuration preservation.
- [x] 2.3 Explain the network-wide relay effect in the dashboard and commit/push the tested implementation.
- [x] 2.4 Confirm blocked websites in fresh normal/private Safari sessions on Mac and iPhone.

## 3. Safari private ODoH follow-up

- [x] 3.1 Seed independent network/device website address sets so private ODoH and cached DNS cannot bypass known website destinations.
- [x] 3.2 Test direct cached connections, scope, IPv4/IPv6 and update/removal; install the guarded update without replacing original agents.
- [x] 3.3 Retest fresh private Safari requests on Mac and iPhone and deliver the follow-up.
