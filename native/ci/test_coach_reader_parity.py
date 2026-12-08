"""Presentation contracts; runtime geometry and menu tests are separate gates."""
from pathlib import Path
import unittest
ROOT = Path(__file__).resolve().parents[1]
class CoachReaderParityTests(unittest.TestCase):
    def test_only_learner_answer_uses_conversation_font(self):
        source = (ROOT/'App/CoachView.swift').read_text()
        self.assertIn('Text(attempt.answer).font(.body)', source)
        composer = source.split('TextField("coach.answerPlaceholder"', 1)[1].split('/// Alternatives', 1)[0]
        self.assertIn('.font(.body)', composer)
        self.assertIn('Text(highlightedPrompt(prompt)).font(CoachType.target(.title3))', source)
        self.assertIn('Text(assessment.correctedAnswer).font(CoachType.target(.body))', source)
    def test_original_is_explicit_menu_action_and_quote_is_decoration(self):
        source = (ROOT/'App/CoachView.swift').read_text()
        block = source.split('if let source = turn.sourceReference {', 1)[1].split('if masked {', 1)[0]
        self.assertIn('Menu {', block)
        self.assertIn('Button("coach.openSource") { Task { await model.openCoachOriginal(turn) } }', block)
        self.assertIn('coach-source-menu-', block)
        self.assertIn('Text(quote).textSelection(.enabled).modifier(CoachQuoteRule())', source)
        self.assertIn('.modifier(CoachQuoteRule())', source.split('Text(highlightedPrompt(prompt))', 1)[1].split('if let message', 1)[0])
        self.assertIn('.accessibilityHidden(true)', source.split('private struct CoachQuoteRule',1)[1].split('private struct',1)[0])
