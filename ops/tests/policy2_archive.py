"""Offline byte verification, never an approval or a publication pin generator."""
from pathlib import Path
import sys

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import policy2_admin as admin

admin.verify_archive(Path(sys.argv[1]))
print('Verified receipt, ARM64 index/manifest/config/layers and published executable')
