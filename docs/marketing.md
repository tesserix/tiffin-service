# Mother’s Den marketing workspace

## Workflow

An owner starts with an occasion, audience and call to action. One proposal covers one destination. Pick a template, guidance and optional photo from the curated folder. The API sends only the brief, selected text, channel and public menu facts to a private Tesserix ADK worker. It returns short copy, rationale and concerns. A disconnected worker leaves manual composition available. An external assistant may submit ideas only. It cannot browse the CRM, see other owners’ messages, vote or publish.

Owners compare the proposed copy with the menu, discuss it and request changes. Each edit starts a new revision. Approvals apply to one revision including the destination, image and optional delivery time. All current owners must approve. A change request blocks release until a revision. A team change requires fresh review. Manual release is the default. Scheduled delivery requires explicit selection and a configured channel. No provider receives a test post on installation.

## Boundaries

* The Go API owns permissions, validation, revision history, assets and delivery. The model has no credentials for Google Drive, Meta or the database. Treat all documents, assistant submissions and generated text as untrusted content.
* The private ADK service runs under a Mother’s Den tenant with a dedicated Solo route, a bounded budget, no tools and structured output. Do not reuse another product’s route or tokens. No browser calls the model gateway.
* Keep product credentials in environment-specific OpenBao paths. Supply references through the workload’s protected runtime configuration. No model credentials or provider tokens in browser storage, prompts or application logs.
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

The repository does not provision the worker, private network, provider accounts or runtime secret injection. All integrations are opt-in. Store each workload’s credentials separately under the Mother’s Den environment in OpenBao. Inject only the variables needed by that workload. Configuration indicators do not test connectivity.

1. Run the agent image behind private HTTPS reachable only by the CRM. Set `MARKETING_WORKER` on the API to its base URL and share a random `MARKETING_WORKER_TOKEN` of at least 32 characters between the two workloads. On the agent alone set `MOTHERSDEN_SOLO_URL`, `MOTHERSDEN_SOLO_HOST`, `MOTHERSDEN_SOLO_MODEL` and `MOTHERSDEN_SOLO_KEY` for a dedicated OpenAI-compatible Solo route supporting structured output. Limit egress to that gateway. Verify both passes fit the 14-second deadline.
2. Share only the curated Drive folder with a dedicated read-only identity. Use Google OAuth offline access with drive.readonly and inject `MARKETING_GOOGLE_CLIENT`, `MARKETING_GOOGLE_SECRET`, `MARKETING_GOOGLE_REFRESH` and `MARKETING_DRIVE_FOLDER` (ID only) on the API. Direct children only, up to 500 files. Google Docs, Markdown and plain text up to 6,000 bytes serve as templates. Prefix names with `skill-` for writing guidance. JPEG and PNG photos have a 3 MiB limit. A changed version requires reselection.
3. Register public PKCE clients `claude` and `chatgpt` where supported, setting the respective exact HTTPS callbacks in `MARKETING_CLAUDE_CALLBACK` and `MARKETING_CHATGPT_CALLBACK`. Sign in to the admin portal first. Add `https://admin-mothersden.fe3dr.com/api/v1/marketing/mcp` from the assistant using scope `marketing:brief`. This implementation needs pre-registered client IDs, resource indicators and S256. No dynamic registration or automatic renewal. Re-authorize after eight hours. Each connection permits 20 distinct submissions. Disconnect under Marketing → My assistants.
4. Set `MARKETING_GRAPH_VERSION` to the supported Graph version. Configure `MARKETING_FACEBOOK_PAGE` and `MARKETING_FACEBOOK_TOKEN` for the approved Page or `MARKETING_WHATSAPP_PHONE`, `MARKETING_WHATSAPP_GROUP` and `MARKETING_WHATSAPP_TOKEN` for an eligible API group. Confirm opt-in and platform policies. Enable `MARKETING_PUBLISH=enabled` only for verified targets. This enables every configured target. A changed target requires a new revision. The workflow considers up to ten due campaigns per minute within 15 minutes of their requested times. An accepted provider request is not proof of receipt by a reader.

## Finding customers

Prioritise meals for one and dinners for working couples. Students and group meals are additional audiences. The customer link is `/meal-updates`. Customers sign in, choose an interest and subscribe to email promotions. Unsubscribing removes the active record. Only owners can view the list. Never use email consent for WhatsApp or provide contact details to the model. Email delivery is outside this feature.

Find local leads runs an owner-initiated OpenStreetMap Overpass query for western Melbourne. It sends a fixed bounding box, calculates straight-line distances locally and displays up to 30 deduplicated places within the configured distance threshold. Listings may be incomplete or stale. Verify serviceability, audience fit and permission before any contact. Only the general meal occasion feeds the composer. The public endpoint is best effort and requires outbound HTTPS. Use a dedicated provider before scaling beyond occasional manual lookup.

## Publication workflow

Apply migration 028 before updating the service. Keep the CloudFormation parameter `MarketingSchedule` disabled until the test destination and credentials are provisioned. Enabling the rule starts a Standard execution every minute even when idle. Both the schedule and the API publication flag must be enabled. Disable both to pause before draining the queue. In-flight provider requests may still finish.

The publish action commits the owner event and sets a due timestamp in one transaction. Scheduled approvals use the same queue. The browser can close after the API acknowledges the request. The next tick asks the API for up to ten opaque revision references. Two workers can run in parallel per execution. Each rechecks the time window, approval set, destination and revision under the team lock. A changed or already claimed job does nothing. No model input, credentials, images or contact details are passed to Step Functions. Draft generation and owner review remain interactive.

Only Lambda invocation failures receive bounded retries with jitter. Failed batches leave unclaimed rows eligible for the next tick. Once claimed, a post never returns to the queue automatically. A lost receipt or a claim older than two minutes requires checking the provider before starting another campaign. Check the MarketingFailureAlarm and AWS/States execution history, including timeouts, plus EventBridge failed invocations. Before enabling production destinations, verify the adapter response with an empty queue, then test an approved sandbox post and a repeated execution against that same revision.
