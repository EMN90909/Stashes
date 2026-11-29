-- Publishing is an anonymous API operation only because the RPC performs its
-- own high-entropy token check. Signed-in clients must not inherit execute
-- permission through Supabase's default function privileges.
revoke execute on function public.nodules_publish(text, text, text, text, text, text, text, text)
  from authenticated;
revoke execute on function public.nodules_publish(text, text, text, text, text, text, text, text)
  from public;
grant execute on function public.nodules_publish(text, text, text, text, text, text, text, text)
  to anon;
