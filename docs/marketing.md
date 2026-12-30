# Mother’s Den marketing workspace

## Workflow

Use Post review to paste existing promotional copy in Admin. Quick edit selects complete sentences and numeric details locally, removes icons and adds one ordering link. Compare with the original before submitting, especially prices, dates and exclusions. The short edit targets 240 characters and Make shorter targets 160. AI rewrite is optional and only appears with a priced worker. The shared monthly reservation limit is A$10. Saving sends the edited post and notes to the owner queue. It does not schedule or publish.

An owner starts with an occasion, audience and call to action. One proposal covers one destination. Pick a template, guidance and optional photo from the curated folder. The API sends only the brief, selected text, channel and public menu facts to a private Tesserix ADK worker. It returns short copy, rationale and concerns. A disconnected worker leaves manual composition available. An external assistant may submit briefs and drafts for review. It cannot browse the CRM, see other owners’ messages, vote or publish.

Owners compare the proposed copy with the menu, discuss it and request changes. Each edit starts a new revision. Approvals apply to one revision including the destination, image and optional delivery time. Migration 032 requires two distinct current owners, including the author of this revision. Saving does not count as approval. A change request blocks release until a revision. A team change requires fresh review. Manual release is the default. Scheduled delivery requires explicit selection and a configured channel. No provider receives a test post on installation.

## Boundaries

* The Go API owns permissions, validation, revision history, assets and delivery. The model has no credentials for Google Drive, Meta or the database. Treat all documents, assistant submissions and generated text as untrusted content.
* The private ADK service runs under a Mother’s Den tenant with a dedicated Solo route, a bounded budget, no tools and structured output. Do not reuse another product’s route or tokens. No browser calls the model gateway.
* Owners save CRM provider credentials under Marketing → Manage connections. The API encrypts each provider record with AES-256-GCM, binding the provider name. The key stays outside RDS in the existing protected Lambda configuration. No model credentials or provider tokens in browser storage, prompts or application logs.
* Personal Claude and ChatGPT accounts are clients of a narrowly scoped MCP tool. They do not fund unattended model inference. Authorize each client per owner and support disconnect. Connector availability depends on account and workspace settings.
* Facebook uses the approved Page ID and Pages publishing permissions. Existing WhatsApp communities use owner handoff. Use Cloud API automation only for a confirmed eligible group. A public invite link is not a messaging destination.
* Queue an approved publication exactly once. A timeout after sending has an unknown outcome. Stop and reconcile with the provider instead of retrying blindly.

## Delivery sequence

1. Establish the private workspace, tests for approval integrity, personal connector consent and safe manual fallback.
2. Connect a read-only folder shared only with the integration identity. Review the curated files and try representative menu briefs on the dedicated gateway. Check unusual claims, attempts to override instructions, missing images and revoked access.
3. Register assistant callbacks and test each owner independently. Confirm a revoked owner and an assistant cannot publish. Use a sandbox Page and an eligible test group to verify the delivery receipt, interleaved edits and ambiguous delivery handling.
4. Release the database and API before the web portal. Keep live delivery disabled until the owners confirm destinations, permissions and copy. Monitor failures without logging prompts, content, tokens or customer data.

## Mother’s Den kit

The reviewed files live in `agent/src/mothersden/kit`. Only the Mother’s Den profile and example accompany the five original prompts. The caption workflow uses positioning and copy in one pass, then starts an independent review with the same evidence. Both openings use one body. Drafts scoring below eight out of ten or carrying blockers remain on hold in the editor. For assistant submissions with blockers, the board receives the brief and concerns only. Review is advisory on manual edits. Each owner must independently verify the actual wording, order link, Melbourne date, photo rights, stock and timing. The agent cannot inspect the photo or browse the destination.

The creative and results prompts are reference material for future visual and measurement workflows. No attribution data is collected here. Treat the proposed order metric as a goal. Never infer orders from engagement. The [upstream skills at the reviewed revision](https://github.com/coreyhaines31/marketingskills/tree/47035bbd89c1b472dc54c011189d234d68e9c234/skills) informed channel fit, evidence checks, community relevance and changing only the opening in a comparison. No upstream scripts or third-party prompt packs run in the service.

## Activation checklist

The repository does not provision the worker, private network, provider accounts or runtime secret injection. All integrations are opt-in. Keep workflow-only credentials in GitHub Actions secrets. Deployment uses AWS OIDC. Never supply provider credentials as build arguments, logs or workflow inputs. Configuration indicators do not test connectivity.

1. Run the ADK image behind private HTTPS reachable by the CRM. Set `MarketingWorkerUrl` and store the worker’s random `MARKETING_WORKER_TOKEN` (32 characters minimum) under Advanced setup → Drafting agent. Configure a dedicated Solo route with `MOTHERSDEN_SOLO_URL`, `MOTHERSDEN_SOLO_HOST` and `MOTHERSDEN_SOLO_MODEL`. Mount a short-lived workload token read-only and point `MOTHERSDEN_SOLO_TOKEN_FILE` to it. Configure Solo to validate issuer, audience, expiry and workload subject, restrict the model and enforce a budget. The worker rereads the token for each draft. A configured but unreadable token file stops generation. The legacy `MOTHERSDEN_SOLO_KEY` is used only if the path is unset. Provider-side federation and billing require separate gateway configuration.
2. Enable Drive API, configure the Google consent audience, and create a web client with redirect `https://admin-mothersden.fe3dr.com/admin/marketing`. In testing, add the dedicated integration account as a test user. Plan for Google verification and seven-day refresh token expiry for an external testing app. Share only the marketing folder with this account. The restricted `drive.readonly` scope can read all files visible to this identity. Register the client ID and secret once under Manage connections → Advanced setup → Google Drive app. Paste the folder link in Shared account and connect Google Drive. The server checks folder visibility and stores the offline grant. Use direct children only, up to 500 files. Prefix guidance names with `skill-`. Google Docs, Markdown and text are limited to 6,000 bytes and photos to 3 MiB.
3. For personal Claude or ChatGPT access, sign in to admin and add `https://admin-mothersden.fe3dr.com/api/v1/marketing/mcp` in the assistant. Use OAuth with S256, a resource indicator and scope `marketing:brief`. The registration endpoint recognizes only pre-registered public callback URLs and returns client IDs `claude` or `chatgpt`. The defaults are `https://claude.ai/api/mcp/auth_callback` and `https://chatgpt.com/connector_platform_oauth_redirect`. If a client requires a dedicated callback, register that exact provider URL under Advanced setup. Support depends on the assistant and plan. Approve in the owner portal. Each grant lasts eight hours and allows 20 distinct submissions. Disconnect under My assistants.
4. Use approved Meta apps and register `https://admin-mothersden.fe3dr.com/admin/marketing?provider=meta` as the exact redirect. Register the app ID, app secret and supported Graph version under Advanced setup. Facebook needs pages_show_list, pages_read_engagement and pages_manage_posts. For an existing WhatsApp Business phone use a Login for Business configuration with WhatsApp management and messaging permissions. This flow does not onboard new phones. Enter the Page ID or phone ID and eligible Cloud API group ID in Shared account. Phone lookup does not verify group access. Test delivery separately after approval. Expired or revoked Meta tokens require reconnecting.
5. Finish sign-in in the same tab within ten minutes. Only the latest pending attempt per provider is valid. Disconnect removes the workspace credential and pending grant while retaining app registration. Revoke access with the provider separately. Keep publishing off until destinations, permissions and approvals are verified. Enabling publishing affects every configured channel.

## Finding customers

Prioritise meals for one and dinners for working couples. Students and group meals are additional audiences. The customer link is `/meal-updates`. Customers sign in, choose an interest and subscribe to email promotions. Unsubscribing removes the active record. Only owners can view the list. Never use email consent for WhatsApp or provide contact details to the model. Email delivery is outside this feature.

Find local leads runs an owner-initiated OpenStreetMap Overpass query for western Melbourne. It sends a fixed bounding box, calculates straight-line distances locally and displays up to 30 deduplicated places within the configured distance threshold. Listings may be incomplete or stale. Verify serviceability, audience fit and permission before any contact. Only the general meal occasion feeds the composer. The public endpoint is best effort and requires outbound HTTPS. Use a dedicated provider before scaling beyond occasional manual lookup.

## Publication workflow

Apply migration 028 before updating the service. Keep the CloudFormation parameter `MarketingSchedule` disabled until the test destination and credentials are provisioned. Enabling the rule starts a Standard execution every minute even when idle. Both the schedule and the API publication flag must be enabled. Disable both to pause before draining the queue. In-flight provider requests may still finish.

The publish action commits the owner event and sets a due timestamp in one transaction. Scheduled approvals use the same queue. The browser can close after the API acknowledges the request. The next tick asks the API for up to ten opaque revision references. Two workers can run in parallel per execution. Each rechecks the time window, approval set, destination and revision under the team lock. A changed or already claimed job does nothing. No model input, credentials, images or contact details are passed to Step Functions. Draft generation and owner review remain interactive.

Only Lambda invocation failures receive bounded retries with jitter. Failed batches leave unclaimed rows eligible for the next tick. Once claimed, a post never returns to the queue automatically. A lost receipt or a claim older than two minutes requires checking the provider before starting another campaign. Check the MarketingFailureAlarm and AWS/States execution history, including timeouts, plus EventBridge failed invocations. Before enabling production destinations, verify the adapter response with an empty queue, then test an approved sandbox post and a repeated execution against that same revision.

## Responding to suspicious assistant activity

In Admin → Marketing → AI security, check the active owners, clients, expiry
times and recent events. Block assistants to stop new grants and submissions.
Revoke all sessions to require every owner to reconnect. Pause AI to also
stop new generation and automated delivery claims. Already running work can
finish. Check queued posts before resuming. Review only suspends paid
drafting and automated delivery while leaving manual review available.
These controls cannot turn on a provider or publishing at deployment level.

Each grant permits 20 unique submissions. Across clients and Admin the
service admits 5 requests per minute and 30 per Melbourne day per owner,
100 per day across owners. Three blocked briefs in 15 minutes trigger an
owner cooldown. Content checks are heuristics and can miss attacks or
reject legitimate material. Review Drive guidance and every draft. Never
supply customer data, credentials or private links. The audit ledger stores
event metadata and cost reservations. Treat owner activity as private.

Apply deploy/030.sql after 029 before releasing the API. Keep MaxDraftAudCents
at zero until a conservative per-draft maximum covering both passes is known
and provider limits are verified. Two generation leases can run at once.
Reservations include failures and stop at A$5 per day or A$10 per month.
These limits exclude infrastructure charges and are not a provider billing cap.

For CloudFront use deploy/marketing-edge.yml in us-east-1 where authorized.
Pass its verified global ARN as MarketingWebACL on mothersden-service.
Supply an empty value only when no ACL is attached and edge rollout is pending.
Preserve the existing parameter on subsequent updates. Verify WebACLId after
deployment. The two approximate one-minute rate limits cover connector traffic
(120 per IP) and combined marketing routes (360 total). WAF inspection charges
apply to the entire distribution. Monitor blocked requests and legitimate
shared-IP traffic. The dashboard does not send external alerts.

## Finished promotions and private photo review

Apply deploy/031.sql after 030. Refresh connector tools after release.
For a finished post provide a brief, channel and caption. Choose one tool.

- For an existing marketing library JPEG or PNG up to 3 MB, use
  `submit_library_campaign` in Claude or ChatGPT with the exact
  `drive_file_id` from the file link. The server checks folder membership,
  pins the version and verifies that the image decodes. It does not create
  another Drive copy. Never put private drafts in a link-accessible folder.
- For a private ChatGPT attachment use `submit_photo_campaign` with a
  supported temporary file reference. A sandbox path cannot transfer.
  When unavailable, use Admin to create the campaign with the photo pasted
  before submission. Claude can reference library photos but cannot send
  ChatGPT file handles.
- Use `submit_campaign_draft` only for intentionally text-only posts.
  Never fall back to text or a brief when a required photo fails.

The assistant has no tool to delete, edit, share, export, publish or vote.
This is an application restriction. The separate Google account retains
its existing Drive permissions. Image decoding does not assess visual quality.

Remove any personal
information before submission. Private uploads use the existing private
media bucket, with metadata stripped and a unique key per image content.
Cancelling the editor does not delete a previously uploaded object.

A Revise result means no owner card was created. Correct the requested
items before trying again. Each attempt counts toward existing limits.
With no worker, the server checks the caption against explicit campaign
rules and listed menu dates. Owners must check photos, rights, claims,
stock and order cutoffs. The optional ADK reviewer uses the submitted
text and curated review rubric when the priced worker is available.
Its score is never an owner vote. Deploy the upgraded worker before
enabling metered review. Never send a photo URL to the model.

Drive is read-only by default. To opt in, reconnect the dedicated account
with file creation enabled and confirm the exact marketing folder. Its
existing sharing settings apply to exports. The last approval triggers a
private-photo export only when enabled. Verify membership and the current
revision again before retrying. A pre-generated Google file ID makes
ambiguous retries safe. Revisions reset approvals and export state.
Already exported copies remain in Drive. Copy approved text or download
the photo for manual sharing. No approval turns on automatic publishing.
