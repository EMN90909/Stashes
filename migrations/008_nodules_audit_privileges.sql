-- Publication audit events are written only by the token-gated publisher.
-- Keep the table private even if a future policy or API exposure changes.
revoke all on table public.nodules_publication_events from anon, authenticated;
