-- Keep the public index compatible with both the native CLI and Noqeriweb.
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
      'description', p.description,
      'versions', p.versions
    ) order by p.namespace, p.name), '[]'::jsonb)
  )
  from (
    select r.namespace, r.name, max(coalesce(p.description, '')) as description,
      jsonb_agg(jsonb_build_object(
        'version', r.version,
        'download', '/v1/packages/' || r.namespace || '/' || r.name || '/' || r.version || '/download',
        'archiveIntegrity', r.archive_integrity,
        'entry', r.entry,
        'yanked', r.yanked
      ) order by r.version desc) as versions
    from nodules_releases r
    join nodules_packages p using (namespace, name)
    where not r.yanked
    group by r.namespace, r.name
  ) p;
$$;

revoke all on function public.nodules_index() from public;
grant execute on function public.nodules_index() to anon, authenticated;
