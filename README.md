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

Supabase is the publishing, token, scanning, approval, takedown, and telemetry control plane. The native Render adapter exposes the same small protocol at `api.nodules`; it never receives a service-role key. The publish token is checked inside the transactional Supabase RPC and the `.ndl` bytes are stored with the immutable release metadata.

The repository is the Noqeri implementation of a crates.io-style registry: a
package has a namespace/name coordinate, immutable semantic versions, a
content digest, dependency metadata, yanking, search, and deterministic `.ndl`
downloads. The wire contract is `nodules-v1` and the package format is `ndl-1`.

The current web stack publishes `noqeri/tern@0.0.2` for native HTTP/web
primitives and `noqeri/components@0.3.0` for the Noqeri-native UI primitive
layer. Tern `0.0.1` is retained as the previous release. Both archives are
built with the native `noqeri pkg pack` command and
contain no Node.js runtime or browser JavaScript dependency.

## Run locally

    noqeri check src/nodules_registry.noqeri
    noqeri check src/nodules_server.noqeri
    noqeri check tests/nodules_registry.noqeri

Build the native Render bootstrap locally with `make api-build`; Docker uses
the same single executable. Set `NODULES_SUPABASE_URL`,
`NODULES_SUPABASE_ANON_KEY`, and `NODULES_PUBLISH_TOKEN` before starting it.

Apply migrations in numeric order. Provision the publish token by storing only
its SHA-256 digest in `nodules_private.publish_tokens`; never commit the token.

The server's storage contracts are explicit Noqeri externs. Deploy the native
bootstrap with `render.yaml`; it is configured for the Render service
`api-nodules` and the public endpoint `api.nodules` once that custom domain's
DNS is pointed at Render. SQL migrations under `migrations/` are the database
contract. No service-role key is needed by the API.

