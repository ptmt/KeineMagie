"""Offline byte verification, never an approval or a publication pin generator."""
from pathlib import Path
import sys

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import policy2_admin as admin

from dataclasses import asdict
from unittest.mock import patch
import policy2_first as first

# Archived image only. No production trust files or authority in this lab.
IMAGE_ID = 'sha256:33ce60d4e61d9368c859593a4f117083410ca89990c9707e651d235dc99c3b77'
PINS = admin.gate.Publication(
    '86bd783171d675496b253168e109ae05dc07d0f6', 50479153491, 1,
    'ghcr.io/ptmt/diktat-server@'+IMAGE_ID, IMAGE_ID,
    '9f25a2ba73a8e705a1edbd1223025aa040b1adf13d9a035714fc327cdb39877d',
    'python@sha256:'+'1'*64, '2'*64, '3'*64, 17306681675,
    'sha256:29e75f63505ccd0ed7f88bb792590310b800483dc088e46fc202b576d00f4359', 'restart-1')
ADAPTER = {
    'policy2_first.py': '6827384df7365a55607394449cb787a430609675d4a2e797cd3fb521f2be80c3',
    'policy2_admin.py': 'e57f9e95174737d60ad5b65625401c73fc62c3d731d589e9bcd3ef18f0fc998c',
    'release_admission.py': 'd302716b96a877c3e13930f30c63b1e2c61a22c48ec714f95e68ef8e8334b259',
    'release_window.py': 'e84092fc48bfc1e6b0be63b29461198d32cb7560ea12182fcf7d21af218117b7',
    'first_host.py': '2c8f19e3545aebb2f7642c402aa991ea032cc53f45b61a675ceb6af04e1f11a0',
}


def document(pins=PINS):
    return dict(publication_sha256=admin.sha(admin.compact(asdict(pins))),
                predecessor=admin.life.CANONICAL_SOURCE,
                denied='2c063ad55c806cdd2eb6ffb0cff0505192e68d0787b46c2b8de6f434db43351d',
                adapter=ADAPTER)


def fixture(pins=PINS):
    return first.parse(admin.compact(document(pins)), pins, ())


if __name__ == '__main__':
    if len(sys.argv) == 3:
        import os
        os.umask(0o077)
        with patch.object(first, 'installed', fixture):
            first.supervise(Path(sys.argv[1]), Path(sys.argv[2]))
    else:
        admin.verify_archive(Path(sys.argv[1]), fixture())
        print('Verified receipt, ARM64 index/manifest/config/layers and published executable')
