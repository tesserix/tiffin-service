alter table orders drop constraint orders_payment_method_check,
  add constraint orders_payment_method_check check(payment_method in ('cod','stripe','payid')),
  add column payid text not null default '',
  add column payid_name text not null default '',
  add check(payment_method <> 'payid' or (payid <> '' and payid_name <> ''));

alter table order_days add column payid_received_by uuid references users(id),
  add column payid_received_at timestamptz;

-- Share the amount and reference across order history, kitchen, delivery and finance.
-- Earlier fees belong to the first non-cancelled delivery only.
create view day_collections as
select d.id as day_id, o.payment_method,
  case when o.payment_method='payid' then 'MD'||upper(left(replace(d.id::text,'-',''),12)) else '' end as payment_reference,
  case when o.payment_method in ('cod','payid') and d.status <> 'cancelled' then
    d.total_cents + case when d.day=(select min(x.day) from order_days x where x.order_id=d.order_id and x.status<>'cancelled')
      then o.owed_applied_cents else 0 end
    else 0 end as collect_cents
from order_days d join orders o on o.id=d.order_id;
