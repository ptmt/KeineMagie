# Situational rewrites — local slice, 2026-12-23

Base f8f08a4. Reuse short_rephrase without changing the wire schema. The generation request asks for a visible situation, audience, tone, purpose and original phrase, with a complete reply rather than a blank. Focused vocabulary retains its mandatory cloze. Assessment asks for preservation of meaning, each requested action, register and grammar, without imposing unstated requirements on older tasks.

From server/: `go test -run '^TestCoachSituational' .` (both contracts red before their respective prompt changes, green after), `go test -race -count=1 -timeout 120s -run 'Coach|Assessment' ./...`, `go vet ./...` passed. Full race command exceeded 480s; not verified. Plain suite hit 150s during TestPodcastRetryRemainingStops/cancel; this test passed separately and `go test -count=1 -timeout 260s ./...` passed in 242.458s.

Synthetic transports only: More generation request and authenticated Check accepting a synthetic alternative verdict without sending the illustrative key. Neither model compliance nor linguistic quality is established. Not published.

## 2026-12-24 — practice and More

After source selection, look up the latest completed exercise in the selected language across the persisted thread, not just six recent messages. A cloze or preposition_case requests short_rephrase; a rewrite or context_translation requests cloze. No previous exercise leaves the choice open. Focused vocabulary keeps its mandatory cloze even if that means two gaps in a row. This narrows the outgoing strict schema and instruction, not the general decoder. No new retry or paid call. A provider ignoring the schema could still return a different valid kind.

`go test -count=1 -run '^TestCoachMoreAlternates' .` failed on both broad enums before the change, then passed (seven clarifications, More → skip → More, two synthetic generations). `go test -count=1 -timeout 360s ./...` passed in 246.962s, `go test -race -count=1 -timeout 150s -run 'Coach|Assessment' ./...` in 45.062s; `go vet ./...` and `git diff --check` passed. Base still f8f08a4; b2b0f9d has no intervening server/coach* changes. Next: test operation difficulty against learner evidence, including More.
