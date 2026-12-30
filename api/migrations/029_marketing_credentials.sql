-- The queue worker needs the attachment and delivery credentials only.
CREATE POLICY marketing_delivery_read ON secrets FOR SELECT USING (
 current_setting('md.scope',true)='marketing'
 AND name IN ('marketing_facebook','marketing_whatsapp','marketing_drive')
);
CREATE POLICY marketing_client_read ON secrets FOR SELECT USING (
 current_setting('md.scope',true)='marketing_clients'
 AND name IN ('marketing_claude','marketing_chatgpt')
);
