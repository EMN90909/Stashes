# Nodules Registry 0.1.5.2

This repository is the public Nodules package index and distribution hub for Noqeri libraries.

## Contract

- The native server is written in Noqeri under `src/`; no Go or JavaScript server is part of the production path.
- Anonymous GET and HEAD are served by the public deployment; authenticated publish is handled by the private Nodules adapter.
- registry/index.json is the committed catalog. Only releases with verified sha256 integrity and safe .ndl paths are loaded.
- .ndl is a deterministic gzip-compressed tar archive containing package.noqeri, .noqeri source, docs, and tests.
- /v1/search, package metadata, versions, advisory metadata, and archive downloads are available to SDK and CLI clients.
- Yanked releases disappear from public metadata and downloads.
- `python3 scripts/verify_registry.py` verifies every committed `.ndl` archive,
  its SHA-256 digest, safe tar members, declared entry and release/index parity.

The private Supabase registry is the publishing, token, scanning, approval, takedown, and telemetry control plane. This public repository intentionally has no credentials and no write API.

## Run locally

    noqeri check src/nodules_registry.noqeri
    noqeri check src/nodules_server.noqeri
    noqeri check tests/nodules_registry.noqeri

The server's storage contracts are explicit Noqeri externs. Deploy with the
environment in `deploy/nodules.env.example`, Redis for metadata acceleration,
and an immutable CDN/object-store origin for `.ndl` archives. SQL migrations
under `migrations/` are the database contract.

