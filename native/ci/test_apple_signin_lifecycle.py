"""Real Apple controllers, suppressed presentation, synthetic auth transport only."""
from pathlib import Path
import subprocess
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[1]
SCRATCH = Path(tempfile.gettempdir())/'km-apple-signin-tests'

class AppleSignInLifecycleTests(unittest.TestCase):
    def test_native_controller_lifecycle(self):
        SCRATCH.mkdir(parents=True, exist_ok=True)
        with tempfile.TemporaryDirectory(prefix='harness-', dir=SCRATCH) as temp:
            p = Path(temp)
            (p/'Sources/Lifecycle').mkdir(parents=True)
            (p/'Tests/LifecycleTests').mkdir(parents=True)
            (p/'Package.swift').write_text('''// swift-tools-version: 6.0
import PackageDescription
let package = Package(name:"Lifecycle", platforms:[.macOS(.v14)], dependencies:[.package(path:"%s")], targets:[.target(name:"Lifecycle",dependencies:[.product(name:"KeineMagieCore",package:"Core")]),.testTarget(name:"LifecycleTests",dependencies:["Lifecycle"])])
''' % (ROOT/'Core'))
            source = (ROOT/'App/AppleLoginCoordinator.swift').read_text()
            (p/'Sources/Lifecycle/AppleLoginCoordinator.swift').write_text(source)
            (p/'Tests/LifecycleTests/AppleTests.swift').write_text((ROOT/'ci/apple_signin_harness.swift').read_text())
            subprocess.run(['swift','test','--package-path',temp,'--scratch-path',str(SCRATCH/'build'),'--cache-path',str(SCRATCH/'cache'),'--config-path',str(SCRATCH/'config'),'--security-path',str(SCRATCH/'security'),'--jobs','2'], check=True)

    def test_root_owns_coordinator_and_exposes_local_cancel(self):
        source = (ROOT/'App/KeineMagieApp.swift').read_text()
        root, gate = source.split('struct LoginGate: View', 1)
        self.assertIn('@State private var apple = AppleLoginCoordinator.live()', root)
        self.assertIn('LoginGate(apple: apple)', root)
        self.assertNotIn('@State private var apple', gate)
        authorizing = gate.split('case .authorizing:', 1)[1].split('case .exchanging:', 1)[0]
        self.assertIn('Button("Abbrechen") { apple.cancel() }', authorizing)
        self.assertIn('apple.sessionChanged()', root)
        self.assertIn('.onDisappear { apple.cancel() }', root)
        self.assertIn('if phase == .background { enteredBackground = true; apple.cancel() }', root)

if __name__ == '__main__': unittest.main()
