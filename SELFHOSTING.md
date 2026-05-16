# Self Hosting Guide

This document explains how to deploy `kizuna` on your own domain and network, either directly on Linux or behind a reverse proxy such as Caddy.

## Overview

`kizuna` serves the HTTP and DNS endpoints that Windows checks for network status. The default values mimic Microsoft behavior, but every important value can be changed through `configs/config.yaml` or environment variables.

If you use a reverse proxy, keep `http.behind_proxy: true` and define trusted proxy CIDRs so client IP extraction remains safe.

## Configuration Model

The service loads `configs/config.yaml` first and then applies environment variables on top. This means you can keep a base file in Git and override per environment in Docker Compose, Kubernetes, or systemd.

A simple flow is to keep endpoint behavior in the config file and network specific data in env values.

Example environment overrides:

```env
KIZUNA_HTTP_ADDR=:8080
KIZUNA_HTTP_BEHIND_PROXY=true
KIZUNA_HTTP_REAL_IP_HEADER=X-Forwarded-For
KIZUNA_DNS_ADDR=:5353
KIZUNA_DNS_A_RECORDS=dns.kizuna.ir=131.107.255.255,connectivity.example.ir=203.0.113.10
KIZUNA_SECURITY_TRUSTED_PROXY_IPS=172.16.0.0/12,10.0.0.0/8,192.168.0.0/16
```

## Domain and DNS Customization

To support another domain, update probe hosts in your Windows clients and expose matching DNS records from `kizuna`.

In config file:

```yaml
dns:
  a_records:
    dns.kizuna.ir.: "131.107.255.255"
    connectivity.example.ir.: "203.0.113.10"
```

In environment variables:

```env
KIZUNA_DNS_A_RECORDS=dns.kizuna.ir=131.107.255.255,connectivity.example.ir=203.0.113.10
```

Hostnames in config should be FQDN values ending with a dot. Hostnames in environment variables are normalized automatically.

## Reverse Proxy with Caddy

A working Caddy example is available at `deploy/caddy/Caddyfile`. It forwards traffic to the app container and passes `X-Forwarded-*` headers.

The important points are:

1. Keep `KIZUNA_HTTP_BEHIND_PROXY=true`.
2. Set `KIZUNA_HTTP_REAL_IP_HEADER=X-Forwarded-For`.
3. Restrict `KIZUNA_SECURITY_TRUSTED_PROXY_IPS` to your proxy networks.

This prevents direct clients from spoofing source addresses through forwarded headers.

## Docker Compose Deployment

Use `docker-compose.yml` in the repository root.

```bash
docker compose up -d --build
```

The compose stack includes:

- `kizuna` for HTTP and DNS probes
- `caddy` for TLS termination and reverse proxying

If you do not need Caddy, remove that service and publish HTTP/DNS ports from `kizuna` directly.

## Linux Host Deployment

For non container setups, use the provided systemd unit and keep config in `/etc/kizuna/config.yaml`.

```bash
sudo cp deploy/systemd/kizuna.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now kizuna
```

## Verification

Check probe responses:

```bash
curl -i http://127.0.0.1/connecttest.txt
curl -i http://127.0.0.1/ncsi.txt
curl -s http://127.0.0.1/healthz
```

Check DNS answers:

```bash
dig @127.0.0.1 -p 53 dns.kizuna.ir A +short
dig @127.0.0.1 -p 53 connectivity.example.ir A +short
```

## Notes for Restricted Networks

In filtered or unstable upstream environments, keep the service local and static. Avoid hard dependency on external probes unless you explicitly enable `upstream.enabled`. Local resolution plus low latency HTTP responses generally produces the most stable client behavior.
