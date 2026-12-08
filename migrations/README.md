# Stashes migrations

Apply migrations/010_stashes_neon.sql to the Neon project before deploying the service. Stashes uses a direct PostgreSQL connection through NEONBASE_DATABASE_URL; it does not use Supabase REST, Supabase Storage, or a service-role key.

The older 001-009 migrations document the historical Nodules/Supabase control plane and are retained for compatibility and audit history. They are not required for a new Neon deployment.

Every release stores immutable metadata in stashes_releases and the compressed .stash bytes in stashes_release_objects. The CLI publish token is sent to the Stashes /v1/publish endpoint and is never stored in Neon by the registry service.
