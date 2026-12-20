create table item_images (
  id uuid primary key default gen_random_uuid(),
  item_id uuid not null references items(id) on delete cascade,
  key text not null,
  position int not null,
  created_at timestamptz not null default now(),
  unique (item_id, position),
  unique (item_id, key)
);
insert into item_images (item_id, key, position) select id, photo_key, 0 from items where photo_key <> '';
