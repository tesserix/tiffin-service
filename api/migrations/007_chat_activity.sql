alter table chat_threads
  add column reply_due timestamptz,
  add column customer_typing_until timestamptz,
  add column agent_typing_until timestamptz;
create index chat_reply_due on chat_threads(reply_due) where reply_due is not null;

-- Start the clock on the first unanswered staff message, including existing chats.
update chat_threads t set reply_due = (
  select min(m.created_at) + interval '30 minutes' from chat_messages m
  where m.thread_id=t.id and m.sender_role='owner'
    and m.seq > (select max(c.seq) from chat_messages c where c.thread_id=t.id and c.sender_role='customer')
) where t.state='active';

create function track_chat_activity() returns trigger language plpgsql as $$
declare msg chat_messages%rowtype;
begin
  if new.state <> 'active' then
    new.reply_due := null;
    new.customer_typing_until := null;
    new.agent_typing_until := null;
  elsif new.last_seq <> old.last_seq then
    select * into strict msg from chat_messages where seq=new.last_seq;
    if msg.sender_role='customer' then
      new.customer_typing_until := null;
      new.reply_due := null;
    else
      new.agent_typing_until := null;
      new.reply_due := coalesce(old.reply_due, msg.created_at + interval '30 minutes');
    end if;
  end if;
  return new;
end $$;
create trigger chat_activity before update of state,last_seq on chat_threads
for each row execute function track_chat_activity();
