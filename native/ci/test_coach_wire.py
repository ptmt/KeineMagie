"""Decode actual authenticated Go Coach handler JSON using production Swift DTOs."""
import os
from pathlib import Path
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[2]
with tempfile.TemporaryDirectory(prefix='coach-wire-', dir=os.environ.get('TMPDIR')) as tmp:
    folder = Path(tmp)
    subprocess.run(['go', 'test', '-run', '^TestCoachWireExport$', '-count=1', '.'], cwd=ROOT/'server', env={**os.environ, 'KM_COACH_WIRE_DIR': tmp}, check=True)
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
   if URL(fileURLWithPath:path).lastPathComponent == "camera.json" {
    let photo = snapshot.turns.first { $0.id == "camera-wire" }!
    precondition(photo.text == "  literal camera question  " && photo.image?.bytes()?.isEmpty == false)
   }
   if URL(fileURLWithPath:path).lastPathComponent == "camera-deleted.json" {
    precondition(snapshot.turns.first { $0.id == "camera-wire" }!.image == nil)
   }
   print("Decoded Go handler: \\(URL(fileURLWithPath:path).lastPathComponent), turns=\\(snapshot.turns.count), observations=\\(snapshot.observations.count)")
  }
 }
}
''')
    subprocess.run(['swiftc', '-parse-as-library', str(ROOT/'native/Core/Sources/KeineMagieCore/Coach.swift'), str(folder/'main.swift'), '-o', str(folder/'decode')], check=True)
    paths = sorted(folder.glob('*.json'))
    assert len(paths) == 12
    subprocess.run([str(folder/'decode'), *map(str, paths)], check=True)
