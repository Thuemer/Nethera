FROM postgres:15@sha256:67dc02dae6e27fa8b4333df9bfdf15265b33ce04186cd7e65c0b8fe67ee37b97
USER root
RUN apt-get update && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends iproute2 nftables fping iputils-ping python3 iperf3 procps ethtool ca-certificates && rm -rf /var/lib/apt/lists/*
ENTRYPOINT ["python3", "/work/router/tests/netlab/run.py"]
