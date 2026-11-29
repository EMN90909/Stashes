-- PostgreSQL standard-conforming strings do not need a doubled backslash for
-- the escaped dot in this expression. Replace the bootstrap constraint with
-- the exact SemVer rule used by the Noqeri CLI.
alter table nodules_releases drop constraint if exists nodules_releases_version_check;
alter table nodules_releases add constraint nodules_releases_version_check
  check (version ~ '^(0|[1-9][0-9]*)[.](0|[1-9][0-9]*)[.](0|[1-9][0-9]*)(-[0-9A-Za-z.-]+)?([+][0-9A-Za-z.-]+)?$');
