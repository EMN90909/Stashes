# Stashes migrations

Historical migration filenames, database objects and RPC identifiers retain their `nodules` names to preserve deployed database compatibility.

Apply these files in numeric order to the Noqeri Supabase project:

1. `001_nodules_catalog.sql` — package, release, dependency and publication metadata.
2. `002_nodules_cache_cdn.sql` — immutable delivery metadata.
3. `003_nodules_supabase_publish.sql` — RLS read policies, immutable `.ndl` bytes and token-gated RPCs.
4. `004_nodules_index_description.sql` — catalog fields consumed by Noqeriweb.
5. `005_nodules_extension_search_path.sql` — Supabase's `extensions.pgcrypto` lookup path.
6. `006_nodules_semver_constraint.sql` — exact PostgreSQL-compatible SemVer check.
7. `007_nodules_publish_privileges.sql` — restrict the publish RPC to the native API's anonymous token-checked route.
8. `008_nodules_audit_privileges.sql` — remove direct API-role privileges from the internal publication audit table.

Only the SHA-256 digest of a publish token is stored in
`nodules_private.publish_tokens`. The token itself belongs in the Render secret
environment and in the CLI environment as `NOQERI_REGISTRY_TOKEN`.
