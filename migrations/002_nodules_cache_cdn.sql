-- Cache/CDN contract for Nodules. Redis is an acceleration layer only;
-- PostgreSQL and object storage remain authoritative.
create table if not exists nodules_delivery_objects (
  namespace text not null,
  name text not null,
  version text not null,
  cdn_key text not null,
  etag text not null,
  cache_control text not null default 'public, max-age=31536000, immutable',
  last_purged_at timestamptz,
  primary key (namespace, name, version),
  foreign key (namespace, name, version) references nodules_releases(namespace, name, version) on delete cascade
);

comment on table nodules_delivery_objects is 'Redis key: nodules:v1:release:<namespace>/<name>@<version>; CDN is immutable by archive integrity.';
