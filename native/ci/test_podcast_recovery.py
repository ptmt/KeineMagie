import json, unittest
from pathlib import Path

class PodcastRecoveryLocalizationTests(unittest.TestCase):
    def test_invalid_batch_warning(self):
        strings=json.loads((Path(__file__).resolve().parents[1]/'App/Localizable.xcstrings').read_text())['strings']
        for lang, words in {'de':('unbrauchbar','Kontingent','nochmals'), 'en':('unusable','personal quota','again'), 'ru':('непригод','квот','снова'), 'es':('inutilizable','cuota personal','volver'), 'fr':('inutilisable','quota personnel','à nouveau')}.items():
            message=strings.get('podcast.invalid_batch',{}).get('localizations',{}).get(lang,{}).get('stringUnit',{}).get('value','')
            for word in words:
                self.assertIn(word,message,lang)

    def test_recovery_catalog_has_five_languages(self):
        catalog=json.loads((Path(__file__).resolve().parents[1]/'App/Localizable.xcstrings').read_text())['strings']
        for key in ['podcast.continue_translation','podcast.continue_preparation','podcast.recovering','podcast.uncertain','podcast.provider_rejected','podcast.saved','podcast.stopped','podcast.technical_details']:
            self.assertEqual(set(catalog.get(key,{}).get('localizations',{})), {'de','en','ru','es','fr'}, key)

if __name__=='__main__': unittest.main()
