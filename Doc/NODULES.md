# Nodules Registry v0.1.5.2

Nodules is Noqeri's package service. The canonical package is a deterministic
`.ndl` archive containing `package.noqeri`, source, documentation and tests.

The production registry policy and HTTP routing live in `src/*.noqeri` and are
compiled with Noqeri. Storage adapters are explicit FFI boundaries: Supabase
PostgreSQL is authoritative for metadata, object storage/CDN serves immutable
archives, and Redis caches index and release metadata. Redis is never the
source of truth.

Stable endpoints:

- `GET /health`
- `GET /v1/status`
- `GET /v1/index`
- `GET /v1/search?q=...`
- `GET /v1/packages/<namespace>/<name>/<version>`
- `GET /v1/packages/<namespace>/<name>/<version>/download`
- authenticated `POST /v1/publish`

The SQL migrations in `migrations/` define package identity, immutable
releases, dependency edges, publication events and CDN delivery metadata.
Archives are content-addressed by `sha256:<digest>` and may be cached with an
immutable one-year CDN policy.

The old Go and JavaScript implementation is retained only in the history of
the repository; it is not part of the Nodules v0.1.5.2 build path.
