create table users (
  id uuid primary key default gen_random_uuid(),
  email text not null unique,
  name text not null default '',
  phone text not null default '',
  owed_cents int not null default 0 check (owed_cents >= 0),
  created_at timestamptz not null default now()
);

create table admin_emails (email text primary key);

create table addresses (
  user_id uuid primary key references users(id) on delete cascade,
  line1 text not null,
  suburb text not null,
  postcode text not null,
  lat double precision not null,
  lng double precision not null,
  distance_km double precision not null,
  instructions text not null default ''
);

create table items (
  id uuid primary key default gen_random_uuid(),
  name text not null,
  description text not null default '',
  kind text not null check (kind in ('item', 'thali')),
  price_cents int not null check (price_cents >= 0),
  photo_key text not null default '',
  active boolean not null default true,
  created_at timestamptz not null default now()
);

create table menu_days (
  day date not null,
  item_id uuid not null references items(id),
  primary key (day, item_id)
);

create table orders (
  id uuid primary key default gen_random_uuid(),
  user_id uuid not null references users(id),
  payment_method text not null check (payment_method in ('cod', 'stripe')),
  owed_applied_cents int not null default 0,
  created_at timestamptz not null default now()
);

create table order_days (
  id uuid primary key default gen_random_uuid(),
  order_id uuid not null references orders(id) on delete cascade,
  day date not null,
  deliver_at timestamptz not null,
  status text not null default 'placed'
    check (status in ('placed','accepted','preparing','ready','out_for_delivery','delivered','cancelled')),
  items_cents int not null,
  delivery_fee_cents int not null,
  total_cents int not null,
  cancel_fee_cents int not null default 0,
  address_text text not null,
  distance_km double precision not null,
  instructions text not null default '',
  phone text not null default '',
  cancelled_at timestamptz,
  created_at timestamptz not null default now()
);
create index order_days_day_idx on order_days (day, status);

create table order_lines (
  id uuid primary key default gen_random_uuid(),
  order_day_id uuid not null references order_days(id) on delete cascade,
  item_id uuid not null references items(id),
  name text not null,
  unit_price_cents int not null,
  qty int not null check (qty > 0)
);
create index order_lines_item_idx on order_lines (item_id);

create table reviews (
  id uuid primary key default gen_random_uuid(),
  user_id uuid not null references users(id),
  item_id uuid not null references items(id),
  order_day_id uuid not null references order_days(id),
  rating int not null check (rating between 1 and 5),
  comment text not null default '',
  created_at timestamptz not null default now(),
  unique (user_id, order_day_id, item_id)
);

create table settings (key text primary key, value jsonb not null);

create table secrets (
  name text primary key,
  ciphertext bytea not null,
  updated_at timestamptz not null default now()
);
