"""Run the Swift AppModel against isolated Go HTTP handlers and synthetic inference."""
import json
from pathlib import Path
import subprocess
import tempfile


if __name__ == '__main__':
    ci = Path(__file__).resolve().parent
    server = ci.parents[1] / 'server'
    with tempfile.TemporaryDirectory() as scratch:
        overlay = Path(scratch) / 'overlay.json'
        overlay.write_text(json.dumps({'Replace': {
            str(server / 'native_final_reduction_test.go'): str(ci / 'final_reduction_test.go')
        }}))
        subprocess.run(['go', 'test', '-overlay', str(overlay), '-count=1', '-v',
                        '-run', '^TestNativeFinalReduction$'], cwd=server, check=True)
