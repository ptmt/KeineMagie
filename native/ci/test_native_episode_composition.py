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
        self.assertIn('ToolbarItem(placement: .principal)', source)
        self.assertNotIn('showSectionSelection', source)
        self.assertIn('state.section = key', source)
        self.assertIn('.accessibilityAddTraits(section == key ? .isSelected : [])', source)
        self.assertNotIn('episode-section-picker', source)
        self.assertIn('container.view.accessibilityElementsHidden = !active', source)
        self.assertIn('container.view.isUserInteractionEnabled = active', source)
        self.assertIn('container.view.accessibilityElements = active ? nil : []', source)
        self.assertNotIn('ScrollView(.horizontal', source)

    def test_scroll_restore_uses_stable_passage_and_intent_fence(self):
        source = (ROOT / 'App/EpisodeReaderView.swift').read_text()
        self.assertIn('EpisodeRowMarker(index: index)', source)
        self.assertIn('state.navigationRevision == revision', source)
        self.assertIn('!list.isDragging', source)
        self.assertNotIn('IndexPath(item: saved.item', source)

    def test_preparation_has_adaptive_compact_status(self):
        source = (ROOT / 'App/PodcastLibraryView.swift').read_text()
        self.assertIn('podcast-detail-cancel', source)
        self.assertIn('ViewThatFits(in: .horizontal)', source)
        self.assertIn('.buttonStyle(.bordered)', source)
        # Cancellation remains the original generation-fenced workflow.
        self.assertIn('await action(job, "cancel")', source)
        self.assertIn('guard isCurrent(generation) else { return }', source)

    def test_issue_identity_and_post_action_readback(self):
        reader = (ROOT / 'App/EpisodeReaderView.swift').read_text()
        model = (ROOT / 'App/AppModel.swift').read_text()
        library = (ROOT / 'App/PodcastLibraryView.swift').read_text()
        self.assertIn('learningFailureEvents[job.id]', reader)
        self.assertIn('passageFailureEvents[job.id]', reader)
        self.assertIn('learningFailureEvents[job.id] = UUID()', model)
        self.assertIn('passageFailureEvents[job.id] = UUID()', model)
        self.assertIn('learningFailureEvents = [:]', model)
        self.assertIn('passageFailureEvents = [:]', model)
        action = library.split('private func action(_ job:', 1)[1].split('} catch', 1)[0]
        self.assertIn('actionFailure =', action.split('await refresh()', 1)[1])
        self.assertNotIn('message == AppL10n.text("podcast.uncertain")', reader)

    def test_cancel_captures_owner_before_async_task(self):
        source = (ROOT / 'App/PodcastLibraryView.swift').read_text()
        cancel = source.split('private func cancelPreparation', 1)[1].split('private func stateLabel', 1)[0]
        self.assertIn('let generation = model.session.generation', cancel)
        self.assertIn('expectedGeneration: generation', cancel)
        self.assertIn('expectedGeneration == nil || expectedGeneration == model.session.generation', source)

if __name__ == '__main__': unittest.main()
