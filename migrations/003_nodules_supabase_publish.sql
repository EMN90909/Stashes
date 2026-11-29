-- Nodules publish/download API for Supabase.
--
-- Public catalog tables are read-only to anonymous clients. Writes go through
-- the token-checked RPC below, so the Render adapter never needs a service-role
-- key. Archive bytes are kept in Postgres for the small, deterministic .ndl
-- limit (8 MiB); an object-store adapter can be added later without changing
-- the public protocol.

create extension if not exists pgcrypto;
create schema if not exists nodules_private;

create table if not exists nodules_release_objects (
  namespace text not null,
  name text not null,
  version text not null,
  archive_bytes bytea not null,
  created_at timestamptz not null default now(),
  primary key (namespace, name, version),
  foreign key (namespace, name, version)
    references nodules_releases(namespace, name, version) on delete cascade,
  check (octet_length(archive_bytes) > 0 and octet_length(archive_bytes) <= 8388608)
);

create table if not exists nodules_private.publish_tokens (
  token_hash bytea primary key,
  label text not null default 'render-api',
  active boolean not null default true,
  created_at timestamptz not null default now(),
  last_used_at timestamptz
);

alter table nodules_packages enable row level security;
alter table nodules_releases enable row level security;
alter table nodules_dependencies enable row level security;
alter table nodules_delivery_objects enable row level security;
alter table nodules_release_objects enable row level security;

drop policy if exists nodules_packages_public_read on nodules_packages;
create policy nodules_packages_public_read on nodules_packages
  for select to anon, authenticated using (true);

drop policy if exists nodules_releases_public_read on nodules_releases;
create policy nodules_releases_public_read on nodules_releases
  for select to anon, authenticated using (not yanked);

drop policy if exists nodules_dependencies_public_read on nodules_dependencies;
create policy nodules_dependencies_public_read on nodules_dependencies
  for select to anon, authenticated using (
    exists (
      select 1 from nodules_releases r
      where r.namespace = nodules_dependencies.namespace
        and r.name = nodules_dependencies.name
        and r.version = nodules_dependencies.version
        and not r.yanked
    )
  );

drop policy if exists nodules_delivery_public_read on nodules_delivery_objects;
create policy nodules_delivery_public_read on nodules_delivery_objects
  for select to anon, authenticated using (
    exists (
      select 1 from nodules_releases r
      where r.namespace = nodules_delivery_objects.namespace
        and r.name = nodules_delivery_objects.name
        and r.version = nodules_delivery_objects.version
        and not r.yanked
    )
  );

drop policy if exists nodules_release_objects_public_read on nodules_release_objects;
create policy nodules_release_objects_public_read on nodules_release_objects
  for select to anon, authenticated using (
    exists (
      select 1 from nodules_releases r
      where r.namespace = nodules_release_objects.namespace
        and r.name = nodules_release_objects.name
        and r.version = nodules_release_objects.version
        and not r.yanked
    )
  );

grant select on nodules_packages, nodules_releases, nodules_dependencies,
  nodules_delivery_objects, nodules_release_objects to anon, authenticated;
revoke insert, update, delete on nodules_packages, nodules_releases,
  nodules_dependencies, nodules_delivery_objects, nodules_release_objects
  from anon, authenticated;

-- The function is intentionally the only anonymous write surface. It is
-- token-gated, fixes search_path, validates all identity fields, checks the
-- archive digest, and writes metadata plus bytes in one transaction.
create or replace function public.nodules_publish(
  p_namespace text,
  p_name text,
  p_version text,
  p_entry text,
  p_archive_sha256 text,
  p_archive_base64 text,
  p_publish_token text,
  p_actor text default null
) returns jsonb
language plpgsql
security definer
set search_path = public, pg_temp
as $$
declare
  archive bytea;
  digest_hex text;
  existing_hash text;
  archive_key text;
begin
  if not exists (
    select 1 from nodules_private.publish_tokens t
    where t.active and t.token_hash = extensions.digest(coalesce(p_publish_token, ''), 'sha256')
  ) then
    raise exception using errcode = '42501', message = 'invalid publish token';
  end if;

  if p_namespace is null or p_namespace !~ '^[a-z0-9][a-z0-9-]{0,63}$'
     or p_name is null or p_name !~ '^[a-z0-9][a-z0-9-]{0,63}$'
     or p_version is null or p_version !~ '^(0|[1-9][0-9]*)[.](0|[1-9][0-9]*)[.](0|[1-9][0-9]*)(-[0-9A-Za-z.-]+)?([+][0-9A-Za-z.-]+)?$'
     or p_entry is null or length(p_entry) = 0 or length(p_entry) > 256
     or p_entry like '/%' or p_entry like '%..%'
  then
    raise exception using errcode = '22023', message = 'invalid nodule identity or entry';
  end if;

  archive := decode(p_archive_base64, 'base64');
  if octet_length(archive) = 0 or octet_length(archive) > 8388608 then
    raise exception using errcode = '22023', message = 'nodule archive exceeds 8 MiB';
  end if;
  digest_hex := encode(extensions.digest(archive, 'sha256'), 'hex');
  if lower(regexp_replace(coalesce(p_archive_sha256, ''), '^sha256:', '')) <> digest_hex then
    raise exception using errcode = '22023', message = 'nodule archive digest mismatch';
  end if;

  select r.archive_integrity into existing_hash
  from nodules_releases r
  where r.namespace = p_namespace and r.name = p_name and r.version = p_version;
  if existing_hash is not null and existing_hash <> 'sha256:' || digest_hex then
    raise exception using errcode = '23505', message = 'release version already exists with a different archive';
  end if;

  insert into nodules_packages(namespace, name)
  values (p_namespace, p_name)
  on conflict (namespace, name) do nothing;

  insert into nodules_releases(namespace, name, version, archive_key,
    archive_integrity, entry, bytes, files)
  values (p_namespace, p_name, p_version,
    p_namespace || '/' || p_name || '/' || p_version || '.ndl',
    'sha256:' || digest_hex, p_entry, octet_length(archive), 1)
  on conflict (namespace, name, version) do nothing;

  insert into nodules_release_objects(namespace, name, version, archive_bytes)
  values (p_namespace, p_name, p_version, archive)
  on conflict (namespace, name, version) do nothing;

  archive_key := p_namespace || '/' || p_name || '/' || p_version || '.ndl';
  insert into nodules_publication_events(namespace, name, version,
    archive_integrity, actor)
  values (p_namespace, p_name, p_version, 'sha256:' || digest_hex,
    nullif(p_actor, ''));

  update nodules_private.publish_tokens
  set last_used_at = now()
  where token_hash = extensions.digest(coalesce(p_publish_token, ''), 'sha256');

  return jsonb_build_object(
    'protocol', 'nodules-v1', 'packageFormat', 'ndl-1',
    'namespace', p_namespace, 'name', p_name, 'version', p_version,
    'archive', archive_key, 'archiveIntegrity', 'sha256:' || digest_hex
  );
end;
$$;

create or replace function public.nodules_download(
  p_namespace text, p_name text, p_version text
) returns text
language sql
stable
security invoker
set search_path = public
as $$
  select encode(o.archive_bytes, 'base64')
  from nodules_release_objects o
  join nodules_releases r using (namespace, name, version)
  where o.namespace = p_namespace and o.name = p_name and o.version = p_version
    and not r.yanked;
$$;

revoke all on function public.nodules_publish(text, text, text, text, text, text, text, text) from public;
grant execute on function public.nodules_publish(text, text, text, text, text, text, text, text) to anon;
revoke all on function public.nodules_download(text, text, text) from public;
grant execute on function public.nodules_download(text, text, text) to anon, authenticated;

comment on table nodules_release_objects is
  'Immutable .ndl bytes for Nodules releases; public reads are limited to non-yanked releases.';

create or replace function public.nodules_index()
returns jsonb
language sql
stable
security invoker
set search_path = public
as $$
  select jsonb_build_object(
    'protocol', 'nodules-v1',
    'packageFormat', 'ndl-1',
    'packages', coalesce(jsonb_agg(jsonb_build_object(
      'namespace', p.namespace,
      'name', p.name,
      'versions', p.versions
    ) order by p.namespace, p.name), '[]'::jsonb)
  )
  from (
    select r.namespace, r.name,
      jsonb_agg(jsonb_build_object(
        'version', r.version,
        'download', '/v1/packages/' || r.namespace || '/' || r.name || '/' || r.version || '/download',
        'archiveIntegrity', r.archive_integrity,
        'entry', r.entry,
        'yanked', r.yanked
      ) order by r.version desc) as versions
    from nodules_releases r
    where not r.yanked
    group by r.namespace, r.name
  ) p;
$$;

revoke all on function public.nodules_index() from public;
grant execute on function public.nodules_index() to anon, authenticated;
