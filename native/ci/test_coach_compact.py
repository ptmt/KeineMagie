"""Compact Coach UI contracts; no provider calls."""
import json
from pathlib import Path
import unittest

ROOT = Path(__file__).resolve().parents[1]
class CoachCompactTests(unittest.TestCase):
    def test_feedback_is_visible_and_review_moves_to_profile(self):
        view = (ROOT/'App/CoachView.swift').read_text()
        bubble, profile = view.split('struct CoachObservationsView: View')
        self.assertNotIn('Menu("coach.review")', bubble)
        self.assertIn('Menu("coach.review")', profile)
        self.assertIn('turn.showsInstruction', bubble)
        self.assertIn('if let explanation = attempt.assessment?.explanation ?? turn.explanation', bubble)
        self.assertIn('coach-submitted-', bubble)
        self.assertIn('coach-stop', bubble)
        self.assertNotIn('CoachSourceView', bubble)
        # Source navigation is available after an answer (or an explicit reveal).
        self.assertIn('''if let source = turn.sourceReference {
                        Text(LocalizedStringKey(source.labelKey), tableName: "CoachSources").font(.caption).foregroundStyle(CoachPalette.secondary)
                        if (turn.sourceReveals ?? 0) > 0 || (turn.attempt != nil && !masked) {
                            Menu {
                                Button("coach.openSource") { Task { await model.openCoachOriginal(turn) } }
                                    .accessibilityIdentifier("coach-source-" + turn.id)
                            } label: {
                                Image(systemName: "ellipsis").frame(width: 44, height: 44).contentShape(Rectangle())
                            }
                            .accessibilityLabel(Text(LocalizedStringKey(source.labelKey), tableName: "CoachSources"))
                            .accessibilityIdentifier("coach-source-menu-" + turn.id)
                            .disabled(!writable)
                        }
                    }''', bubble)
        feedback = bubble.split('if let attempt = turn.attempt, !masked {', 1)[1]
        self.assertIn('''if let explanation = attempt.assessment?.explanation ?? turn.explanation,
                           attempt.assessmentState == nil || attempt.assessmentState == "completed" {
                            Text(explanation).font(.callout).textSelection(.enabled)
                                .accessibilityIdentifier("coach-explanation")
                        }''', feedback)
        self.assertIn('if attempt.assisted { Text("coach.assisted").font(.caption) }', feedback)
        # A preanswer source reveal remains a Hint, with its quote and explanation.
        self.assertIn('''if turn.attempt == nil, (turn.sourceReveals ?? 0) > 0, let quote = turn.quote {
                        Text("coach.hint").font(.caption)
                        Text(quote).textSelection(.enabled).modifier(CoachQuoteRule())
                        if let explanation = turn.explanation { Text(explanation).font(.callout) }
                    }''', bubble)
        # Evidence corrections belong to Profile; answer feedback stays in chat.
        for label, outcome in [('coach.count.correct', 'correct'), ('coach.count.wrong', 'wrong'), ('coach.exclude', 'excluded')]:
            control = f'Button("{label}") {{ model.sendCoach("review", text: "{outcome}", turnID: turn.id) }}'
            self.assertIn(control, profile)
            self.assertNotIn(f'Button("{label}")', bubble)
        self.assertNotIn('model.sendCoach("review"', bubble)
        self.assertIn('(turn.attempt?.assessmentState != nil && turn.attempt?.assessmentState != "completed")', profile)
        self.assertIn('CoachObservationsView()', (ROOT/'App/EpisodeReaderView.swift').read_text())
        self.assertNotIn('$0.action != "reveal"', bubble)
        self.assertIn('Text("coach.hint")', bubble)
        self.assertNotIn('Text(LocalizedStringKey("coach.target.', bubble)
    def test_answer_group_recovery(self):
        view = (ROOT/'App/CoachView.swift').read_text()
        self.assertIn('Divider()', view.split('CoachTurnView(turn: turn)', 1)[0].split('CoachTurn.historyWindow', 1)[1])
        attempt = view.split('if let attempt = turn.attempt, !masked {', 1)[1]
        self.assertIn('Text("coach.answerPlaceholder")', attempt.split('Text(attempt.answer)', 1)[0])
        self.assertEqual(attempt.count('model.sendCoach("recheck"'), 1)
        self.assertIn('model.sendCoach("recheck"', attempt.split('.confirmationDialog(', 1)[1])

    def test_native_labels_have_five_locales(self):
        strings = json.loads((ROOT/'App/Localizable.xcstrings').read_text())['strings']
        for key in ['coach.earlier','coach.latest','coach.awaiting','coach.unanswered','coach.working','coach.ambiguous',
                    'coach.answerPlaceholder','coach.assessment.failed','coach.assessment.saved','coach.assessment.retry']:
            self.assertEqual(set(strings[key]['localizations']), {'de','en','ru','es','fr'})
        self.assertEqual(strings['coach.ambiguous']['localizations']['ru']['stringUnit']['value'], 'Не могу уверенно проверить')

if __name__ == '__main__': unittest.main()
