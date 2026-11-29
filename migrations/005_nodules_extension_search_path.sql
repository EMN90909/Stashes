-- Supabase installs pgcrypto in the extensions schema. Keep the definer
-- function's search path explicit while allowing its digest calls.
alter function public.nodules_publish(text, text, text, text, text, text, text, text)
  set search_path = public, extensions, pg_temp;
