"""KM002 native wiring gates. Runtime acceptance remains a separate simulator gate."""
import unittest
import json
from pathlib import Path
ROOT = Path(__file__).resolve().parents[1]
class FeedRefreshSurfaceTests(unittest.TestCase):
    def test_pull_refresh_is_upstream_and_background_poll_is_read_only(self):
        view=(ROOT/'App/PodcastLibraryView.swift').read_text()
        self.assertIn('.refreshable { await Task { await model.refreshPodcastFeeds() }.value }', view)
        tabs=(ROOT/'App/MainTabsView.swift').read_text()
        self.assertIn('await model.refreshPodcasts()',tabs)
        self.assertNotIn('refreshPodcastFeeds()',tabs)
    def test_simulator_coverage_uses_opt_in_fixture_only(self):
        source=(ROOT/'App/SimulatorSessionFixture.swift').read_text()
        self.assertIn('/v1/podcasts/subscriptions/refresh',source)
        test=(ROOT/'UITests/PodcastUITests.swift').read_text()
        self.assertIn('testKM002PullRefreshPendingSuccessAndFailure',test)

    def test_refresh_copy_has_five_locales(self):
        strings=json.loads((ROOT/'App/Localizable.xcstrings').read_text())['strings']
        for suffix in ['pending','failed','updated']:
            self.assertEqual(set(strings['podcast.refresh.'+suffix]['localizations']), {'de','en','ru','es','fr'})
