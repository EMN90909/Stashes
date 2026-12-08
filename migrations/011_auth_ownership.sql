alter table stashes_packages add column if not exists owner_auth_id text;
alter table stashes_packages add column if not exists owner_email text;
create index if not exists stashes_packages_owner_auth_idx on stashes_packages(owner_auth_id);
