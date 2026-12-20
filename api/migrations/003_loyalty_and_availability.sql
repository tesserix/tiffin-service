alter table users add column loyalty_id text unique;

create table points_ledger (
  id uuid primary key default gen_random_uuid(),
  user_id uuid not null references users(id),
  delta int not null check (delta <> 0),
  reason text not null check (reason in ('earn', 'redeem', 'refund', 'adjust')),
  order_day_id uuid references order_days(id),
  actor_user_id uuid references users(id),
  note text not null default '',
  created_at timestamptz not null default now()
);
create index points_ledger_user_idx on points_ledger (user_id, created_at desc);
create unique index points_earn_once on points_ledger (order_day_id) where reason = 'earn';
create unique index points_redeem_once on points_ledger (order_day_id) where reason = 'redeem';
create unique index points_refund_once on points_ledger (order_day_id) where reason = 'refund';

create table rewards (
  id uuid primary key default gen_random_uuid(),
  name text not null,
  description text not null default '',
  points_cost int not null check (points_cost > 0),
  photo_key text not null default '',
  active boolean not null default true,
  created_at timestamptz not null default now()
);

create table order_rewards (
  id uuid primary key default gen_random_uuid(),
  order_day_id uuid not null references order_days(id) on delete cascade,
  reward_id uuid not null references rewards(id),
  name text not null,
  points_cost int not null,
  qty int not null check (qty > 0)
);

create table day_overrides (
  day date primary key,
  closed boolean not null default false,
  max_meals int check (max_meals >= 0),
  note text not null default ''
);

alter table order_days add column deliver_until timestamptz;
alter table order_days add column lat double precision, add column lng double precision;
