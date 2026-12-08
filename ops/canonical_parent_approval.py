#!/usr/bin/env python3
"""Trusted-parent-only construction contract. Does not generate review or consent.

The supervising parent must authenticate the actual reviewer run, report, receipt,
independence and user authorization OUTSIDE this program before issuing its proof.
Possession of this script is not authority to issue approval. See the runbook.
"""
import argparse
import os
from pathlib import Path
import sys
from types import SimpleNamespace
import keinemagie_lifecycle as lifecycle


def construct(args):
    proof_snapshot = lifecycle.input_snapshot(args.trusted_parent_proof, private=True)
    proof = lifecycle.strict_json(proof_snapshot[1])
    lifecycle.exact_fields(proof, 'version subject provenance review_report_sha256 review_receipt_sha256 '
        'user_consent_sha256 owner_consent_sha256 review_provenance_verified reviewer_independent user_authorized')
    approval = dict(proof, evidence={name: str(Path(getattr(args, name)).absolute())
                                   for name in ('review_report', 'review_receipt', 'user_consent')})
    consent_snapshot = lifecycle.input_snapshot(args.owner_consent, private=True)
    snapshots = lifecycle.validate_parent_approval(approval, consent_snapshot)
    captured = lifecycle.CanonicalActivation('', (lifecycle.json.dumps(approval) + '\n').encode())
    lifecycle.verify_activation_source(SimpleNamespace(source=args.source), captured)
    lifecycle.require(lifecycle.input_snapshot(args.trusted_parent_proof, private=True) == proof_snapshot
                      and lifecycle.input_snapshot(args.owner_consent, private=True) == consent_snapshot
                      and all(lifecycle.input_snapshot(p, private=True) == snap for p, snap in snapshots.items()),
                      'parent construction input changed')
    lifecycle.private_atomic(Path(args.output).absolute(), captured.approval_bytes, exclusive=True)
    lifecycle.require(lifecycle.input_snapshot(args.output, private=True)[1] == captured.approval_bytes,
                      'approval publication mismatch')


def main():
    os.umask(0o077)
    parser = argparse.ArgumentParser(description=__doc__)
    for name in ('trusted-parent-proof', 'review-report', 'review-receipt', 'user-consent',
                 'owner-consent', 'source', 'output'):
        parser.add_argument('--' + name, required=True)
    try:
        construct(parser.parse_args())
    except Exception:
        print('Parent approval construction refused; no execution authorized.', file=sys.stderr)
        return 1
    return 0


if __name__ == '__main__':
    sys.exit(main())
