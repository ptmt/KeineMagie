import pathlib
import unittest

class PublicationReceiptTests(unittest.TestCase):
    def test_ci_exports_exact_build_output_not_mutable_tag(self):
        text = (pathlib.Path(__file__).resolve().parents[2] / '.github/workflows/server-docker.yml').read_text()
        self.assertIn('id: image', text)
        self.assertIn('steps.image.outputs.digest', text)
        self.assertIn('name: server-image-receipt', text)
        self.assertIn('image-receipt.json', text)

if __name__ == '__main__':
    unittest.main()
