# Website DNS enforcement tests

These tests use local production-generated fixtures and disposable Linux namespaces.
No request is sent to the home router or real public DNS services.

```sh
cd router/agent
go test -race ./...
NETHERA_DNS_EXPORT=/tmp/nethera-dns-fixtures go test -run TestDNSGuardExportFixtures .
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go test -c -o /tmp/nethera-dns-guard.test
cd ../..
docker build -f router/tests/dns-guard/Dockerfile -t nethera-dns-guard-tests:local router/tests/dns-guard
docker run --rm --network none --cap-add NET_ADMIN \
  -e NETHERA_DNS_INTEGRATION=1 \
  -v /tmp/nethera-dns-guard.test:/guard.test:ro \
  nethera-dns-guard-tests:local /guard.test -test.v -test.run TestDNSGuard
docker run --rm --privileged --network none \
  -v "$PWD/router/tests/dns-guard:/tests:ro" \
  -v /tmp/nethera-dns-fixtures:/fixtures \
  nethera-dns-guard-tests:local python3 /tests/network.py /fixtures
```

Match `GOARCH` to the Docker host. The network test creates uniquely named
namespaces inside its disposable container and removes them in `finally`.
Checks include per-MAC versus network scope, TCP/UDP DNS redirection, dedicated
resolver blocking, IPv4/IPv6, allowed HTTPS, router-originated DNS, and removal.
The 66 packet checks also reproduce external resolution followed by a direct
cached website connection, and verify scoped destination rejection and removal.
The real resolver test checks A, AAAA and HTTPS queries, including subdomains.
These tests cannot certify an existing iPhone/Safari relay session: test fresh
normal and private sessions on the physical devices after installation.
