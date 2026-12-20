create table chat_threads (
  id uuid primary key default gen_random_uuid(),
  user_id uuid not null unique references users(id) on delete cascade,
  created_at timestamptz not null default now(),
  last_seq bigint not null default 0,
  customer_read_seq bigint not null default 0,
  owner_read_seq bigint not null default 0
);

create table chat_messages (
  seq bigserial primary key,
  id uuid not null unique default gen_random_uuid(),
  thread_id uuid not null references chat_threads(id) on delete cascade,
  sender_role text not null check (sender_role in ('customer','owner')),
  sender_id uuid not null references users(id),
  body text not null check (char_length(body) between 1 and 2000),
  client_msg_id text not null check (char_length(client_msg_id) between 8 and 64),
  created_at timestamptz not null default now(),
  unique (thread_id, sender_id, client_msg_id)
);
create index chat_messages_thread_idx on chat_messages (thread_id, seq);

create table chef_emails (email text primary key);
alter table chat_threads
  add column ticket bigint not null default 0,
  add column state text not null default 'idle' check(state in ('idle','waiting','active','ended')),
  add column agent uuid references users(id),
  add column revision bigint not null default 0,
  add check ((state='active') = (agent is not null));
create unique index one_active_chat on chat_threads(agent) where agent is not null;
create index queue_order on chat_threads(ticket) where state in ('waiting','active');
create index recent_messages on chat_messages(sender_id, created_at);

alter table orders add column dietary text not null default '' check(length(dietary)<=500),
  add column entered_by uuid references users(id);

-- Events commit with their source change. No contact, message or medical text in bells.
create table notifications (
  id bigserial primary key,
  recipient uuid not null references users(id),
  staff boolean not null,
  kind text not null,
  subject text not null,
  created_at timestamptz not null default now(),
  seen boolean not null default false
);
create index notification_feed on notifications(recipient,staff,id desc);

create function notify_kitchen(customer uuid, event text, ref text, target uuid default null)
returns void language sql as $$
  insert into notifications(recipient,staff,kind,subject)
  select id,true,event,ref from users u
  where (target is null or id=target) and
    (exists(select from admin_emails where email=u.email)
      or (event like 'chat.%' and exists(select from chef_emails where email=u.email)));
  insert into notifications(recipient,staff,kind,subject)
  select customer,false,event,ref where customer is not null;
$$;

create function chat_event() returns trigger language plpgsql as $$
declare event text;
begin
  if new.state <> old.state then
    event := 'chat.' || new.state;
  elsif new.last_seq <> old.last_seq then
    if (select sender_role from chat_messages where seq=new.last_seq)='owner' then
      insert into notifications(recipient,staff,kind,subject) values(new.user_id,false,'chat.reply',new.id);
      return new;
    end if;
    perform notify_kitchen(null,'chat.message',new.id::text,new.agent);
    return new;
  else
    return new;
  end if;
  perform notify_kitchen(new.user_id,event,new.id::text);
  return new;
end $$;
create trigger chat_events after update of state,last_seq on chat_threads
for each row execute function chat_event();

create function order_event() returns trigger language plpgsql as $$
begin
  if tg_op='INSERT' or new.status<>old.status or new.total_cents<>old.total_cents then
    perform notify_kitchen((select user_id from orders where id=new.order_id),
      'order.' || case when tg_op='UPDATE' and new.status=old.status then 'updated' else new.status end,
      new.day::text);
  end if;
  return new;
end $$;
create trigger order_events after insert or update of status,total_cents on order_days
for each row execute function order_event();
