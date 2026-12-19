# Offline preservation diagnostic (no authority)

Run from the root with a primed Go cache:

```sh
python3 -IB -m unittest discover -s ops/tests -p test_release_window.py -v
```

`release_window.observe` accepts trusted disposable mounts, state root, trusted local validator and the current `forward_cutover.validate` constraints. Only the test derives pins from synthetic data. Never take executable paths from an untrusted snapshot. No approval, runner invocation, activation or write to supplied stores. Compare observations of the **same** paths and sidecars, not independent copies with different inodes.

`compare(history, before, after)` treats a previous inventory as context only. A change before the fresh baseline is not by itself a maintenance write; it is not proof of normal use either. Without history pass `None`, not an empty inventory. The current snapshot must independently validate, including every uncertainty pin. Compare every checkpoint to the frozen start, never refresh it on failure. Changed bytes, metadata, lock identities or constraints stop comparison. Two equal endpoints cannot exclude a transient write, establish exclusion, rule out already admitted work or settle unknown charges.

The fixture simulates one data mount, three failed jobs (including lost summary reduction), a Coach visit and an existing quota. Two fresh Go test processes reopen the same stores and exercise recovery and claim, not a full service boot. The separate `TestForwardDoublePublic` covers denied operations, unchanged quota and zero synthetic response calls. Private file modes matter: application reads can normalize a 0644 lock to 0600; that is drift, not an exception.

## Boundary with the existing transition

`forward_host.inputs` requires a v2 subject, independent report and maintenance consent bound to its digest. `activation_writer` and the old-image check pin a specific predecessor and recovery chain. `forward_cutover` requires exact current inventory, uncertain files, validator and owner, writer checks, drain, archives and held-start checks. This is a one-time transition, not recurring admission. Per-event explanations of all usage since a prior observation are not a v2 field. A supervisor requiring them is imposing a separate policy; this diagnostic neither satisfies nor overrides it.

For missing attribution, retain **unknown**. Obtain independent contemporaneous records if the existing policy requires them; otherwise remain blocked under that policy. A separately reviewed future protocol could start a prospective epoch after authenticated writer identity, admission fence, positive drain and exclusive locks. Validate and preserve the complete locked state including all liabilities, independently bind the baseline and compare it through held startup before admission. Fail on unsupported or active work. Record subsequent mutations with transaction-bound sequence and receipt references for future attribution. Never backfill events from hashes or treat an unknown charge as safe to resend. Such a protocol needs a new recurring predecessor/receipt contract and review; nothing here installs it.
