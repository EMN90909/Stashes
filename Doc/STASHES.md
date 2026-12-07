# Stashes Registry v0.1.5.2

Stashes is Noqeri's package service. The canonical package is a deterministic
`.ndl` archive containing `package.noqeri`, source, documentation and tests.

The production registry policy and HTTP routing live in `src/*.noqeri` and are
compiled with Noqeri. The current bootstrap transport is one small native
executable in `server/stashes_api.cpp`; it is deliberately only an I/O adapter
until the Noqeri HTTP FFI is emitted by the compiler. Supabase PostgreSQL is
authoritative for metadata and the bounded immutable `.ndl` bytes. A future
object-storage/CDN adapter can replace that byte column without changing the
protocol.

The public brand is Stashes; existing `nodules-v1`, `ndl-1`, `.ndl`, SQL and RPC identifiers are compatibility contracts. See the [migration notes](../README.md#compatibility-with-existing-clients).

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
the repository; it is not part of the Stashes v0.1.5.2 build path.
