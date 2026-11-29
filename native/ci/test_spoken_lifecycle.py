"""Source guard supplements mounted/native expiry tests for a disk-error path."""
import unittest
from pathlib import Path
ROOT = Path(__file__).resolve().parents[2]

class SpokenLifecycleTests(unittest.TestCase):
    def test_open_arms_private_expiry_before_fallible_preview_storage(self):
        source = (ROOT / 'native/App/SpokenAnswerView.swift').read_text()
        opened = source.split('private func open() async {', 1)[1].split('private func transcribe(', 1)[0]
        storage = opened.index('try model.spokenPreview(')
        self.assertLess(opened.index('capture.identity('), storage)
        self.assertLess(opened.index('constrain(value)'), storage)
        self.assertLess(opened.index('constrain(value)'), opened.index('record = value'))

    def test_sheet_lifecycle_releases_the_model_private_preview_cache(self):
        source = (ROOT / 'native/App/SpokenAnswerView.swift').read_text()
        expiry = source.split('private func expire() {', 1)[1].split('private func close()', 1)[0]
        close = source.split('private func close()', 1)[1].split('private func fail(', 1)[0]
        for lifecycle in [expiry, close]:
            self.assertIn('model.forgetSpokenPreview(', lifecycle)
            self.assertIn('record = nil', lifecycle)
            self.assertIn('preview = ""', lifecycle)
