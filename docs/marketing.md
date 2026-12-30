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
