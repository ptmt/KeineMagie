# KM004 provider audit — 2026-11-29

Verified via official-domain search results (model + vision guide) and actual browser-rendered Sign in with ChatGPT preview-limitations page on 2026-11-29. Initial web_extract backend could not extract; fallback search/browser succeeded. No owner credentials or inference accessed.

- Existing server/coach.go pins `gpt-6.1-terra`; keep it and existing quota/owner route, not a new billed key.
- Official model page https://developers.openai.com/api/docs/models/gpt-6.1-terra confirms image input and text output and Responses support.
- Official vision guide https://developers.openai.com/api/docs/guides/images-vision confirms Responses `input_image` with base64 data URL alongside `input_text`. No public image URL or Files upload is necessary. Image inputs consume quota/tokens; no cost-free claim.
- Official plan-auth limitations https://developers.openai.com/siwc/token-sharing-open-source/preview-limitations.md explicitly permit image input when selected model supports it; require store:false, stream:true and input array. Files API and audio are unsupported on that route. The page lists max_output_tokens among unsupported fields: audit existing provider transport filtering rather than blindly copying existing Coach body.
- Public documentation does NOT prove the specific owner account's entitlement. Preserve runtime exact-model catalog check; no fallback, unsolicited paid acceptance, new cap or key. No provider vision quality claim from fixtures.

Local acceptance must verify exact real adapter payload with a loopback synthetic transport. Physical camera and authenticated provider vision remain separate unverified boundaries.
