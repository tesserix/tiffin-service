create table item_sizes (
  item_id uuid not null references items(id) on delete cascade,
  size text not null check (size in ('small','medium','large')),
  price_cents int not null check (price_cents >= 0),
  primary key (item_id, size)
);
create table item_components (
  item_id uuid not null,
  size text not null,
  component_id uuid not null references items(id),
  qty int not null check (qty between 1 and 20),
  primary key (item_id, size, component_id),
  foreign key (item_id, size) references item_sizes(item_id, size) on delete cascade
);
