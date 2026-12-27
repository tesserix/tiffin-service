\set ON_ERROR_STOP on
\connect mothersden
SET ROLE mothersden_app;
DO $$
BEGIN
  IF has_schema_privilege(current_user, 'public', 'CREATE')
     OR has_table_privilege(current_user, 'admin_emails', 'INSERT')
     OR has_table_privilege(current_user, 'chef_emails', 'UPDATE')
     OR NOT has_table_privilege(current_user, 'users', 'INSERT')
     OR (SELECT count(*) FROM schema_migrations) <> 8
     OR (SELECT count(*) FROM admin_emails) <> 1 THEN
    RAISE EXCEPTION 'Unexpected Mother’s Den privileges or schema';
  END IF;
END $$;
