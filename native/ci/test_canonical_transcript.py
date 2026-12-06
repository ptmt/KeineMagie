"""Native contract checks complement real Swift and Go runtime coverage."""
from pathlib import Path
import unittest
ROOT = Path(__file__).resolve().parents[1]
class CanonicalTranscriptUI(unittest.TestCase):
    def test_server_units_are_complete_reading_blocks(self):
        source = (ROOT/'App/EpisodeReaderView.swift').read_text()
        self.assertIn('job.readingUnits.filter', source)
        self.assertIn('unit.segmentIDs', source)
        self.assertIn('star.leadinghalf.filled', source)
        self.assertIn('episode-unit-menu-', source)
        self.assertIn('readerWidth >= 700', source)
        self.assertNotIn('.swipeActions', source)
    def test_exact_source_selection_is_separate_from_translation(self):
        source = (ROOT/'App/EpisodeReaderView.swift').read_text()
        self.assertIn('TranslationSelectableText', source)
        self.assertIn('if translated {', source)
        self.assertIn('unit.segmentIDs.count == 1', source)
        self.assertIn('saveEpisodeVocabulary', source)
    def test_pending_raw_units_use_numeric_membership_for_view_identity(self):
        source = (ROOT/'App/EpisodeReaderView.swift').read_text()
        self.assertIn('id: \\.segmentIDs', source)
