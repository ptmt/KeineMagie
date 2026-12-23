"""Runnable localization and login-surface contracts; no Xcode dependency."""
import json
import plistlib
import re
import unittest
from pathlib import Path

NATIVE = Path(__file__).resolve().parents[1]
LOCALES = {'de', 'en', 'ru', 'es', 'fr'}

class FinalReductionTests(unittest.TestCase):
    def test_summary_retry(self):
        catalog = json.loads((NATIVE / 'App/Localizable.xcstrings').read_text())['strings']
        view = (NATIVE / 'App/EpisodeReaderView.swift').read_text()
        for suffix in ('action', 'unknown', 'continuation', 'recovery', 'unavailable', 'unconfirmed'):
            key = 'episode.summary.retry.' + suffix
            self.assertIn(key, view)
            entries = catalog[key]['localizations']
            self.assertEqual(set(entries), LOCALES)
            for entry in entries.values():
                value = entry['stringUnit']['value']
                self.assertTrue(value.strip())
                self.assertNotIn('%', value)

    def test_native_confirmation(self):
        catalog = json.loads((NATIVE / 'App/Localizable.xcstrings').read_text())['strings']
        view = (NATIVE / 'App/EpisodeReaderView.swift').read_text()
        for suffix in ('action', 'warning', 'confirm', 'unavailable', 'translation'):
            key = 'episode.summary.final.' + suffix
            self.assertIn(key, view)
            entries = catalog[key]['localizations']
            self.assertEqual(set(entries), LOCALES)
            for entry in entries.values():
                value = entry['stringUnit']['value']
                self.assertTrue(value.strip())
                self.assertNotIn('%', value)

class LoginSurfaceTests(unittest.TestCase):
    def test_four_capability_rows_and_native_bottom_auth(self):
        source = (NATIVE / 'App/KeineMagieApp.swift').read_text()
        gate = source.split('struct LoginGate: View')[1].split('private struct FeatureRow: View')[0]
        self.assertEqual(re.findall(r'FeatureRow\("(feature\.[^"]+)"', gate),
                         ['feature.translator', 'feature.dictation', 'feature.podcasts', 'feature.coach'])
        self.assertIn('.safeAreaInset(edge: .bottom)', gate)
        self.assertIn('NativeAppleButton', gate)
        self.assertNotIn('ChatGPT', gate)
        self.assertNotIn('.accessibilityLabel(', gate)  # Apple supplies matching native localized label.
        for phase in ['offline', 'restoring', 'preparing', 'authorizing', 'exchanging', 'loggingOut']:
            self.assertIn('case .' + phase, gate)
        for phase, following in [('preparing', 'authorizing'), ('authorizing', 'exchanging'), ('exchanging', 'loggingOut')]:
            section = gate.split('case .' + phase + ':', 1)[1].split('case .' + following + ':', 1)[0]
            self.assertIn('Button("Abbrechen") { apple.cancel() }', section)
        coordinator = (NATIVE / 'App/AppleLoginCoordinator.swift').read_text()
        self.assertIn('session.cancelLogin()', coordinator)
        self.assertIn('session.message', gate)

class LocalizationTests(unittest.TestCase):
    def test_coach_source_families_resolve_in_the_rendered_table(self):
        source = (NATIVE / 'App/CoachView.swift').read_text()
        render = next(line for line in source.splitlines() if 'Text(LocalizedStringKey(source.labelKey)' in line)
        named = re.search(r'tableName:\s*"([^"\n]+)"', render)
        table = named.group(1) if named else 'Localizable'
        strings = json.loads((NATIVE / 'App' / (table + '.xcstrings')).read_text())['strings']
        for family in ['podcast', 'translation', 'dictation', 'vocabulary']:
            key = 'coach.source.' + family
            self.assertTrue(key in strings, ('source label resolves against wrong table', table, key))
            self.assertEqual(set(strings[key]['localizations']), LOCALES)
            for locale in LOCALES:
                value = strings[key]['localizations'][locale]['stringUnit']['value']
                self.assertTrue(value.strip())
                self.assertNotEqual(value, key)

    def test_app_catalog_covers_every_ui_literal_and_five_locales(self):
        catalog = json.loads((NATIVE / 'App/Localizable.xcstrings').read_text())
        self.assertEqual(catalog['sourceLanguage'], 'de')
        keys = set(catalog['strings'])
        for path in (NATIVE / 'App').glob('*.swift'):
            source = path.read_text()
            # Explicit named-table Text resolves against that table, not Localizable.
            named = r'Text\("([^"\n]+)",\s*tableName:\s*"([^"\n]+)"\)'
            for key, table in re.findall(named, source):
                strings = json.loads((NATIVE / 'App' / (table + '.xcstrings')).read_text())['strings']
                self.assertIn(key, strings, (path.name, table, key))
                self.assertEqual(set(strings[key]['localizations']), LOCALES)
            source = re.sub(named, 'Text(verbatim: "")', source)
            literals = re.findall(r'(?<![A-Za-z0-9_])(?:Text|Label|Button|Section|ProgressView|FeatureRow|navigationTitle|accessibilityLabel)\(\s*"([^"\n]*)"', source)
            for key in literals:
                if key.startswith('https://') or key == 'Keine Magie':
                    continue
                self.assertIn(key, keys, (path.name, key))
        for path in (NATIVE / 'App').glob('*.swift'):
            for key in re.findall(r'AppL10n\.text\("([^"]+)"(?!\s*\+)', path.read_text()):
                self.assertIn(key, keys, (path.name, key))
            # Dynamic action labels use a closed server action vocabulary.
            if '"coach.quick." + action.action' in path.read_text():
                for action in ['practice', 'more', 'explain', 'progress', 'reveal']:
                    self.assertIn('coach.quick.' + action, keys, (path.name, action))
        for key, entry in catalog['strings'].items():
            self.assertEqual(set(entry['localizations']), LOCALES, key)
            baseline = entry['localizations']['de']['stringUnit']['value']
            for language, value in entry['localizations'].items():
                self.assertTrue(value['stringUnit']['value'].strip(), (key, language))
                self.assertEqual(value['stringUnit']['state'], 'translated')
                self.assertEqual(re.findall(r'%(?:\d+\$)?[di@]', value['stringUnit']['value']),
                                 re.findall(r'%(?:\d+\$)?[di@]', baseline), (key, language))
        for locale in LOCALES:
            info = (NATIVE / 'App' / (locale + '.lproj') / 'InfoPlist.strings').read_text()
            self.assertIn('NSLocalNetworkUsageDescription', info)

    def test_podcast_source_and_manual_feed_labels_have_five_translations(self):
        catalog = json.loads((NATIVE / 'App/Localizable.xcstrings').read_text())['strings']
        for key in ['podcast.sources.expanded', 'podcast.subscribe', 'podcast.discovery.privacy',
                    'podcast.subscriptions', 'podcast.subscriptions.empty', 'podcast.feed.refresh',
                    'podcast.unsubscribe', 'podcast.source.failed']:
            self.assertIn(key, catalog)
            translations = catalog[key]['localizations']
            self.assertEqual(set(translations), LOCALES, key)
            self.assertEqual(len({v['stringUnit']['value'] for v in translations.values()}), 5, key)

    def test_camera_table_and_permission_have_five_translations(self):
        catalog = json.loads((NATIVE / 'App/DictationCamera.xcstrings').read_text())['strings']
        source = (NATIVE / 'App/DictationCamera.swift').read_text()
        used = set(re.findall(r'(?:cameraText|\.failure)\("(dictation\.camera\.[^"]+)"', source))
        self.assertTrue(used)
        self.assertTrue(used <= set(catalog))
        for key, entry in catalog.items():
            self.assertEqual(set(entry['localizations']), LOCALES, key)
            for value in entry['localizations'].values():
                self.assertTrue(value['stringUnit']['value'].strip())
        for locale in LOCALES:
            info = (NATIVE / 'App' / (locale + '.lproj') / 'InfoPlist.strings').read_text()
            self.assertIn('NSCameraUsageDescription', info)
        for name in ['Info.plist', 'Info-Debug.plist']:
            self.assertIn('NSCameraUsageDescription', plistlib.loads((NATIVE / 'Config' / name).read_bytes()))

    def test_podcast_dynamic_labels_and_errors_are_localized(self):
        catalog = json.loads((NATIVE / 'App/Localizable.xcstrings').read_text())['strings']
        for key in ['podcast.episode', 'podcast.language.de_ru', 'podcast.language.ru_de',
                    'podcast.failed', 'podcast.state.unknown', 'podcast.time.range'] + [
                    'podcast.state.' + state for state in
                    ['queued', 'fetching', 'transcribing', 'translating', 'ready', 'failed', 'cancelled']]:
            self.assertIn(key, catalog)
            self.assertEqual(set(catalog[key]['localizations']), LOCALES)
        source = (NATIVE / 'App/PodcastLibraryView.swift').read_text()
        for raw in ['Text(job.state)', 'Text(error)', 'error.localizedDescription', '?? "Episode"']:
            self.assertNotIn(raw, source)
        self.assertIn('AppL10n.text("podcast.state.', source)

    def test_optional_share_extension_has_five_locale_resources(self):
        root = NATIVE / 'ShareExtension'
        source = (root / 'ShareViewController.swift').read_text()
        used = set(re.findall(r'NSLocalizedString\("([^"]+)"', source))
        self.assertEqual(used, {'share.placeholder', 'share.save.failed', 'share.save.detail', 'share.close', 'share.invalid'})
        for locale in LOCALES:
            table = dict(re.findall(r'"([^"\n]+)"\s*=\s*"((?:\\.|[^"\\])*)";',
                                   (root / (locale + '.lproj') / 'Localizable.strings').read_text()))
            self.assertEqual(set(table), used)
            self.assertTrue(all(table.values()))

    def test_core_resources_complete_and_placeholder_safe(self):
        root = NATIVE / 'Core/Sources/KeineMagieCore'
        tables = {}
        for locale in sorted(LOCALES):
            path = root / 'Resources' / (locale + '.lproj') / 'Localizable.strings'
            self.assertTrue(path.exists(), str(path))
            tables[locale] = dict(re.findall(r'"([^"\n]+)"\s*=\s*"((?:\\.|[^"\\])*)";', path.read_text()))
        for locale, table in tables.items():
            self.assertEqual(set(table), set(tables['de']), locale)
            for key, value in table.items():
                self.assertTrue(value.strip(), (key, locale))
                self.assertEqual(re.findall(r'%(?:\d+\$)?[di@]', value),
                                 re.findall(r'%(?:\d+\$)?[di@]', tables['de'][key]), (key, locale))
        used = set()
        for path in root.glob('*.swift'):
            used.update(re.findall(r'CoreL10n\.text\("([^"]+)"', path.read_text()))
        self.assertTrue(used)
        self.assertEqual(used, set(tables['de']))
        helper = (root / 'Localization.swift').read_text()
        self.assertIn('bundle: .module', helper)
        package = (NATIVE / 'Core/Package.swift').read_text()
        self.assertIn('defaultLocalization: "de"', package)
        self.assertIn('.process("Resources")', package)

    def test_bundle_language_negotiation_metadata(self):
        for name in ['Info.plist', 'Info-Debug.plist']:
            data = plistlib.loads((NATIVE / 'Config' / name).read_bytes())
            self.assertEqual(data['CFBundleDevelopmentRegion'], 'de')
            self.assertEqual(set(data['CFBundleLocalizations']), LOCALES)
        # Validate the tracked source, not an ignored generated project which
        # is deliberately absent before XcodeGen in a clean CI checkout.
        project = (NATIVE / 'project.yml').read_text()
        self.assertRegex(project, r'developmentLanguage:\s*de\b')
        regions = re.search(r'knownRegions:\s*\[([^\]]+)\]', project)
        self.assertIsNotNone(regions)
        self.assertEqual({item.strip() for item in regions.group(1).split(',')}, LOCALES)

if __name__ == '__main__':
    unittest.main()
