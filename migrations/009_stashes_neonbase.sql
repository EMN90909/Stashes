-- Stashes v0.1.5.6 Neonbase SQL schema & Object Storage setup
-- Replaces legacy Nodules naming while preserving backwards-compatible views.

create table if not exists stashes_users (
  id bigint generated always as identity primary key,
  github_id text not null unique,
  username text not null unique,
  display_name text not null default '',
  avatar_url text not null default '',
  created_at timestamptz not null default now()
);

create table if not exists stashes_sessions (
  token text primary key,
  github_id text not null references stashes_users(github_id) on delete cascade,
  username text not null,
  created_at timestamptz not null default now(),
  expires_at timestamptz not null
);

create table if not exists stashes_packages (
  namespace text not null,
  name text not null,
  license text not null default 'MIT OR Apache-2.0',
  description text not null default '',
  category text not null default 'Libraries',
  repository_url text not null default '',
  provider text not null default 'github',
  owner_github_id text not null default '',
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  primary key (namespace, name),
  check (namespace ~ '^[a-z0-9][a-z0-9-]{0,63}$'),
  check (name ~ '^[a-z0-9][a-z0-9-]{0,63}$'),
  check (provider in ('github', 'gitlab', 'bitbucket', 'cli', 'core'))
);

create table if not exists stashes_releases (
  namespace text not null,
  name text not null,
  version text not null,
  archive_key text not null,
  archive_integrity text not null,
  entry text not null default 'src/main.noqeri',
  bytes bigint not null,
  files integer not null,
  yanked boolean not null default false,
  published_at timestamptz not null default now(),
  primary key (namespace, name, version),
  foreign key (namespace, name) references stashes_packages(namespace, name) on delete cascade,
  check (archive_integrity ~ '^sha256:[0-9a-f]{64}$'),
  check (bytes > 0 and bytes <= 16777216),
  check (files > 0 and files <= 512)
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
  provider text not null default 'github',
  actor text not null default '',
  created_at timestamptz not null default now()
);

create index if not exists stashes_releases_latest_idx
  on stashes_releases(namespace, name, published_at desc)
  where not yanked;

-- Neonbase Object Storage bucket for .stash archives
insert into storage.buckets (id, name, public)
values ('stashes', 'stashes', true)
on conflict (id) do nothing;
