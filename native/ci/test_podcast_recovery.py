import json, unittest
from pathlib import Path

class PodcastRecoveryLocalizationTests(unittest.TestCase):
    def test_recovery_catalog_has_five_languages(self):
        catalog=json.loads((Path(__file__).resolve().parents[1]/'App/Localizable.xcstrings').read_text())['strings']
        for key in ['podcast.continue_translation','podcast.continue_preparation','podcast.recovering','podcast.uncertain','podcast.provider_rejected','podcast.saved','podcast.stopped','podcast.technical_details']:
            self.assertEqual(set(catalog.get(key,{}).get('localizations',{})), {'de','en','ru','es','fr'}, key)

if __name__=='__main__': unittest.main()
