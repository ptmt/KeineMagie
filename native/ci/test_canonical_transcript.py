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

    def test_sheet_submits_captured_source_and_owner_fence(self):
        source = (ROOT/'App/EpisodeReaderView.swift').read_text()
        self.assertEqual(source.count('model.captureEpisodeVocabulary(job,'), 2)
        self.assertIn('model.saveEpisodeVocabulary(draft, term: term)', source)
        self.assertNotIn('private struct VocabularyDraft', source)
        self.assertIn('EpisodeNavigation.matches(query, segments: job.segments)', source)
        self.assertIn('TranscriptSelection.matches(query, in: job.segments[index].text)', source)
