-- Nodules v0.1.5.2 canonical metadata schema.
-- Archive bytes are stored in object storage/CDN; PostgreSQL stores identity,
-- immutable release metadata, dependency edges and publication audit events.
create table if not exists nodules_packages (
  namespace text not null,
  name text not null,
  description text not null default '',
  repository_url text,
  created_at timestamptz not null default now(),
  primary key (namespace, name),
  check (namespace ~ '^[a-z0-9][a-z0-9-]{0,63}$'),
  check (name ~ '^[a-z0-9][a-z0-9-]{0,63}$')
);

create table if not exists nodules_releases (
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
  foreign key (namespace, name) references nodules_packages(namespace, name) on delete cascade,
  check (version ~ '^(0|[1-9][0-9]*)\\.(0|[1-9][0-9]*)\\.(0|[1-9][0-9]*)(-[0-9A-Za-z.-]+)?(\\+[0-9A-Za-z.-]+)?$'),
  check (archive_integrity ~ '^sha256:[0-9a-f]{64}$'),
  check (bytes > 0 and bytes <= 8388608),
  check (files > 0 and files <= 256)
);

create table if not exists nodules_dependencies (
  namespace text not null,
  name text not null,
  version text not null,
  dependency_namespace text not null,
  dependency_name text not null,
  dependency_version text not null,
  primary key (namespace, name, version, dependency_namespace, dependency_name),
  foreign key (namespace, name, version) references nodules_releases(namespace, name, version) on delete cascade
);

create table if not exists nodules_publication_events (
  id bigint generated always as identity primary key,
  namespace text not null,
  name text not null,
  version text not null,
  archive_integrity text not null,
  actor text,
  created_at timestamptz not null default now()
);

create index if not exists nodules_releases_latest_idx on nodules_releases(namespace, name, published_at desc) where not yanked;
