"""Source regression complements (does not replace) native runtime tests."""
from pathlib import Path
import unittest
ROOT = Path(__file__).resolve().parents[1]
class EpisodeCompositionTests(unittest.TestCase):
    def test_empty_transcript_uses_unavailable_view_before_tools(self):
        source = (ROOT / 'App/EpisodeReaderView.swift').read_text()
        self.assertIn('if job.segments.isEmpty {', source)
        self.assertIn('ContentUnavailableView', source, 'Empty transcript must not render search/time tools')
        self.assertIn('} else { transcript }', source)
    def test_native_selection_keeps_visited_sections_mounted(self):
        source = (ROOT / 'App/EpisodeReaderView.swift').read_text()
        self.assertIn('Picker(selection:', source, 'Four long titles belong in a native menu')
        self.assertIn('episode-section-picker', source)
        self.assertIn('.accessibilityHidden(section != key)', source)
        self.assertIn('.allowsHitTesting(section == key)', source)
        self.assertNotIn('ScrollView(.horizontal', source)

    def test_preparation_has_adaptive_compact_status(self):
        source = (ROOT / 'App/PodcastLibraryView.swift').read_text()
        self.assertIn('podcast-detail-cancel', source)
        self.assertIn('ViewThatFits(in: .horizontal)', source)
        self.assertIn('.buttonStyle(.bordered)', source)
        # Cancellation remains the original generation-fenced workflow.
        self.assertIn('await action(job, "cancel")', source)
        self.assertIn('guard isCurrent(generation) else { return }', source)

    def test_cancel_captures_owner_before_async_task(self):
        source = (ROOT / 'App/PodcastLibraryView.swift').read_text()
        cancel = source.split('private func cancelPreparation', 1)[1].split('private func stateLabel', 1)[0]
        self.assertIn('let generation = model.session.generation', cancel)
        self.assertIn('expectedGeneration: generation', cancel)
        self.assertIn('expectedGeneration == nil || expectedGeneration == model.session.generation', source)

if __name__ == '__main__': unittest.main()
