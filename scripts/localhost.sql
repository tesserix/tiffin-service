-- Local dev login fixtures only. Run after API startup and menu seeding.
begin;
insert into users(email,name,phone) values
 ('mia@example.test','Mia Patel','0491570006'),
 ('ben@example.test','Ben Lee','0491570007'),
 ('zoe@example.test','Zoe Rao','0491570008'),
 ('admin1@example.test','Alex Kitchen',''),
 ('admin2@example.test','Jo Kitchen',''),
 ('chef@example.test','Chef Dev','')
 on conflict(email) do nothing;
insert into addresses(user_id,line1,suburb,postcode,lat,lng,distance_km)
 select id,'1 Test Street','Richmond','3121',-37.82,144.99,2
 from users where email in ('mia@example.test','ben@example.test','zoe@example.test')
 on conflict(user_id) do nothing;
insert into admin_emails values ('admin1@example.test'),('admin2@example.test') on conflict do nothing;
insert into chef_emails values ('chef@example.test') on conflict do nothing;
-- Reserved test address only. Preserve existing settings, including a disabled PayID.
update settings set value=value || '{"payid":"kitchen@example.test","payid_name":"Demo Kitchen (test only)"}'::jsonb
where key='config' and not (value ? 'payid');
commit;
