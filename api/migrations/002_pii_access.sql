create table pii_access (
  id uuid primary key default gen_random_uuid(),
  admin_user_id uuid not null references users(id),
  subject_kind text not null check (subject_kind in ('order_day', 'customer')),
  subject_id uuid not null,
  at timestamptz not null default now()
);
create index pii_access_subject_idx on pii_access (subject_kind, subject_id);
