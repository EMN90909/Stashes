-- Stashes on Neon PostgreSQL.
-- Metadata and immutable .stash bytes live in Neon; no Supabase REST or storage API is required.

create table if not exists stashes_packages (
  namespace text not null,
  name text not null,
  license text not null default 'MIT OR Apache-2.0',
  description text not null default '',
  category text not null default 'Libraries',
  repository_url text not null default '',
  provider text not null default 'cli',
  owner_github_id text not null default '',
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  primary key (namespace, name),
  check (namespace ~ '^[a-z0-9][a-z0-9-]{0,63}$'),
  check (name ~ '^[a-z0-9][a-z0-9-]{0,63}$')
);

create table if not exists stashes_releases (
  namespace text not null,
  name text not null,
  version text not null,
  archive_key text not null,
  archive_integrity text not null,
  entry text not null,
  bytes bigint not null,
  files integer not null,
  yanked boolean not null default false,
  published_at timestamptz not null default now(),
  primary key (namespace, name, version),
  foreign key (namespace, name) references stashes_packages(namespace, name) on delete cascade,
  check (version ~ '^(0|[1-9][0-9]*)[.](0|[1-9][0-9]*)[.](0|[1-9][0-9]*)(-[0-9A-Za-z.-]+)?([+][0-9A-Za-z.-]+)?$'),
  check (archive_integrity ~ '^sha256:[0-9a-f]{64}$'),
  check (bytes > 0 and bytes <= 8388608),
  check (files > 0 and files <= 512),
  check (entry !~ '^/' and entry !~ '(^|/)[.][.]($|/)' and entry <> '')
);

create table if not exists stashes_release_objects (
  namespace text not null,
  name text not null,
  version text not null,
  archive_bytes bytea not null,
  created_at timestamptz not null default now(),
  primary key (namespace, name, version),
  foreign key (namespace, name, version) references stashes_releases(namespace, name, version) on delete cascade,
  check (octet_length(archive_bytes) > 0 and octet_length(archive_bytes) <= 8388608)
);

create table if not exists stashes_dependencies (
  namespace text not null,
  name text not null,
  version text not null,
  dependency_namespace text not null,
  dependency_name text not null,
  dependency_version text not null,
  primary key (namespace, name, version, dependency_namespace, dependency_name),
  foreign key (namespace, name, version) references stashes_releases(namespace, name, version) on delete cascade
);

create table if not exists stashes_publication_events (
  id bigint generated always as identity primary key,
  namespace text not null,
  name text not null,
  version text not null,
  archive_integrity text not null,
  provider text not null default 'cli',
  actor text not null default '',
  created_at timestamptz not null default now()
);

create index if not exists stashes_releases_latest_idx
  on stashes_releases(namespace, name, published_at desc) where not yanked;
