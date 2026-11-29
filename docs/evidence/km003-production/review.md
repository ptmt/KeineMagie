# Independent review closeout

All reported findings are resolved with behavioral RED/GREEN regressions:

1. Production startup omitted the packaged decoder selector: now wired through loadConfig, tested without activating billing.
2. Unsupported usage evidence could be lost after revoked auth: independent bounded raw/hash/size evidence persists before auth-fenced publication.
3. Maximum escaped receipts exceeded the old reader ceiling: matched 32 MiB read/write limits and an actual 4096-row worst-case readback regression.
4. Persisted duration strings could bypass the size bound via JSON compaction: explicit 32-byte bound plus exact receipt equality; malformed ledgers remain byte-identical.

Additional parent regression rejects different usage receipts that round to the same amount. Actual-container RED found ordinary M4A needs seeking; an unlinked inherited fd fixes that without file/network protocols. The last independent narrow re-review returns PASS. Earlier broad review found no additional concrete flaws outside those items. This is scoped review, not a claim that a paid provider or physical microphone was tested.

Full external review transcripts and test receipts are listed in verification.json.
