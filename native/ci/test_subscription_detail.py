"""Subscription presentation boundaries; runtime interactions are in XCTest."""
import json
from pathlib import Path
import unittest
ROOT = Path(__file__).resolve().parents[1]
class SubscriptionDetailTests(unittest.TestCase):
    def test_detail_copy_in_five_locales(self):
        strings = json.loads((ROOT/'App/Localizable.xcstrings').read_text())['strings']
        for key in ['podcast.latest', 'podcast.imported', 'podcast.subscription.actions', 'podcast.unsubscribe.confirm', 'podcast.unsubscribe.hint']:
            self.assertEqual(set(strings.get(key, {}).get('localizations', {})), {'de','en','ru','es','fr'}, key)
    def test_detail_uses_cached_model_without_reads_artwork_or_player(self):
        source = (ROOT/'App/PodcastLibraryView.swift').read_text()
        detail = source.split('private func feedDetail(')[1].split('private func jobDetail(')[0]
        for forbidden in ['.task', '.onAppear', 'PodcastArtwork(', 'URLSession', 'refreshPodcasts()', 'playback', 'paidConsent']:
            self.assertNotIn(forbidden, detail)
        self.assertIn('episode.publicationDate', detail)
        self.assertNotIn('Text(published)', detail)
        self.assertIn('.modifier(PodcastSubscriptionActions(', detail)
        self.assertIn('.alert("podcast.unsubscribe.confirm"', source.split('private struct PodcastSubscriptionActions:')[1])
