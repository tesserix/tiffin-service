-- The application role is neither the table owner nor a BYPASSRLS role.
-- Owner-executed aggregate views expose no order, chat or customer identifiers.
create view daily_bookings with (security_barrier=true) as
 select d.day, sum(l.qty)::int as meals
 from order_days d join order_lines l on l.order_day_id=d.id
 where d.status <> 'cancelled' group by d.day;

create view queue_position with (security_barrier=true) as
 select position, waiting from (
   select user_id, count(*) over w as position,
          count(*) filter (where state='waiting') over w as waiting
   from chat_threads where state in ('active','waiting')
   window w as (order by ticket)
 ) ranks where user_id::text=current_setting('md.actor',true);

alter view day_collections set (security_invoker=true);

create function md_actor() returns uuid language sql stable as $$
 select nullif(current_setting('md.actor',true),'')::uuid
$$;

-- Membership and identity must agree even if a request hits the vendor host.
create function md_vendor() returns boolean language sql stable security definer
 set search_path from current as $$
 select current_setting('md.scope',true)='vendor' and exists(
   select from users u join admin_emails a on a.email=u.email
   where u.id=md_actor() and u.email=current_setting('md.email',true))
$$;

alter table admin_emails enable row level security;
create policy self on admin_emails for select using (email=current_setting('md.email',true));
alter table chef_emails enable row level security;
create policy self on chef_emails for select using (email=current_setting('md.email',true));

alter table users enable row level security;
create policy self on users using (
 md_vendor() or (email=current_setting('md.email',true)
 and (id=md_actor() or current_setting('md.scope',true)='login'))
);

alter table addresses enable row level security;
create policy self on addresses using (md_vendor() or user_id=md_actor());
alter table orders enable row level security;
create policy self on orders using (md_vendor() or user_id=md_actor());
alter table order_days enable row level security;
create policy self on order_days using (exists(select from orders o where o.id=order_id));
alter table order_lines enable row level security;
create policy self on order_lines using (exists(select from order_days d where d.id=order_day_id));
alter table order_rewards enable row level security;
create policy self on order_rewards using (exists(select from order_days d where d.id=order_day_id));
alter table reviews enable row level security;
create policy self on reviews using (
 md_vendor() or (user_id=md_actor() and exists(select from order_days d where d.id=order_day_id))
);
alter table points_ledger enable row level security;
create policy self on points_ledger using (
 md_vendor() or (user_id=md_actor() and (order_day_id is null or exists(select from order_days d where d.id=order_day_id)))
);
alter table chat_threads enable row level security;
create policy self on chat_threads using (md_vendor() or user_id=md_actor());
alter table chat_messages enable row level security;
create policy thread on chat_messages for select using (exists(select from chat_threads t where t.id=thread_id));
create policy send on chat_messages for insert with check (
 sender_id=md_actor() and exists(select from chat_threads t where t.id=thread_id)
 and ((sender_role='customer' and not md_vendor()) or (sender_role='owner' and md_vendor()))
);
alter table notifications enable row level security;
create policy self on notifications using (recipient=md_actor() and staff=md_vendor());
alter table pii_access enable row level security;
create policy owner on pii_access using (md_vendor());
alter table secrets enable row level security;
create policy owner on secrets using (md_vendor());

-- Only attached triggers can deliver notifications to other recipients.
alter function chat_event() security definer;
alter function order_event() security definer;
alter function chat_event() set search_path from current;
alter function order_event() set search_path from current;
revoke execute on function notify_kitchen(uuid,text,text,uuid) from public;
