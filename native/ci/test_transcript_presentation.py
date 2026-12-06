"""Presentation wiring; behavioral tests execute the pure Swift grouping contract."""
from pathlib import Path
import unittest
ROOT = Path(__file__).resolve().parents[1]
class TranscriptPresentationIntegration(unittest.TestCase):
    def test_grouping_is_full_transcript_then_clipped_and_actions_are_constituent_owned(self):
        source = (ROOT/'App/EpisodeReaderView.swift').read_text()
        for token in ['TranscriptPresentation.groups(job.segments)', 'TranscriptPresentation.visible(', 'ForEach(groups)', 'ForEach(group.indices, id: \\.self)', 'EpisodeRowMarker(index: index)', 'episode-segment-\\(index)', 'passageButton(index, starred: starred)', 'savePassage(index, starred: starred)', 'TranscriptPresentation.anchor(for:', '.id(index)', '.id("episode-block-\\(group.id)")']:
            self.assertIn(token, source)
        self.assertNotIn('savePassage(group.', source)
        self.assertNotIn('setPassage(job, index: group.', source)
    def test_adaptive_columns_and_original_search_and_navigation_remain(self):
        source = (ROOT/'App/EpisodeReaderView.swift').read_text()
        for token in ['TranscriptPresentation.parallel(', 'HStackLayout', 'VStackLayout', 'highlighted(segment.text)', 'highlighted(translation)', 'EpisodeNavigation.matches(query, segments: job.segments)', 'selected = value.segmentID', 'state.navigationRevision == revision', 'saved.distanceFromTop', 'verticalSizeClass == .compact', 'if scrollsChrome { transcriptTools }']:
            self.assertIn(token, source)
