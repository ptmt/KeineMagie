"""Decode actual authenticated Go Coach handler JSON using production Swift DTOs."""
import os
from pathlib import Path
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[2]
with tempfile.TemporaryDirectory(prefix='coach-wire-', dir=os.environ.get('TMPDIR')) as tmp:
    folder = Path(tmp)
    subprocess.run(['go', 'test', '-run', '^Test(CoachWireExport|AutoVocabularyHandler)$', '-count=1', '.'], cwd=ROOT/'server', env={**os.environ, 'KM_COACH_WIRE_DIR': tmp}, check=True)
    (folder/'main.swift').write_text('''import Foundation
@main struct WireCheck {
 static func main() throws {
  for path in CommandLine.arguments.dropFirst() {
   let data = try Data(contentsOf: URL(fileURLWithPath: path))
   let snapshot = try JSONDecoder().decode(CoachSnapshot.self, from: data)
   if URL(fileURLWithPath:path).lastPathComponent == "context-translation.json" {
    let word = snapshot.turns.first { $0.id == "context-word" }!
    precondition(word.kind == "context_translation" && word.targetText == "abholen" && word.answerLanguage == "en")
   }
   let filename = URL(fileURLWithPath:path).lastPathComponent
   if filename.hasPrefix("auto-") {
    let turn = snapshot.turns.last!
    precondition(turn.id == "practice" && turn.kind == "cloze" && turn.clue == "Go to see a place")
    precondition(turn.quote == nil && turn.source?.text == "" && turn.source?.recordID == "original")
    precondition(turn.source?.sourceFamily == (filename == "auto-dictation.json" ? "dictation" : "translation"))
   }
   if URL(fileURLWithPath:path).lastPathComponent == "camera.json" {
    let photo = snapshot.turns.first { $0.id == "camera-wire" }!
    precondition(photo.text == "  literal camera question  " && photo.image?.bytes()?.isEmpty == false)
   }
   if URL(fileURLWithPath:path).lastPathComponent == "camera-deleted.json" {
    precondition(snapshot.turns.first { $0.id == "camera-wire" }!.image == nil)
   }
   for family in ["dictation", "vocabulary"] where URL(fileURLWithPath:path).lastPathComponent == family + "-source.json" {
    let turn = snapshot.turns.first { $0.id == "balanced-" + family }!
    precondition(turn.source?.sourceFamily == family && turn.source?.version?.isEmpty == false)
    precondition(turn.source?.originID == turn.sourceID && turn.quote?.isEmpty == false && turn.source?.text == "")
    precondition(turn.sourceReveals == 1 && turn.assisted)
    if family == "vocabulary" { precondition(turn.source?.jobID?.isEmpty == false) }
   }
   print("Decoded Go handler: \\(URL(fileURLWithPath:path).lastPathComponent), turns=\\(snapshot.turns.count), observations=\\(snapshot.observations.count)")
  }
 }
}
''')
    subprocess.run(['swiftc', '-parse-as-library', str(ROOT/'native/Core/Sources/KeineMagieCore/Coach.swift'), str(folder/'main.swift'), '-o', str(folder/'decode')], check=True)
    paths = sorted(folder.glob('*.json'))
    assert len(paths) == 18
    subprocess.run([str(folder/'decode'), *map(str, paths)], check=True)
