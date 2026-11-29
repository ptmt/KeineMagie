import SwiftUI
import AVFoundation
import KeineMagieCore

struct SpokenAnswerView: View {
    let turn: CoachTurn
    @Environment(AppModel.self) private var model
    @Environment(\.dismiss) private var dismiss
    @Environment(\.scenePhase) private var scenePhase
    @State private var capture = SpokenCaptureCoordinator(recorder: SpokenRecorderFactory.make(), store: SpokenRecorderFactory.store())
    @State private var player = DictationPlayer()
    @State private var record: SpokenAnswerRecord?
    @State private var configuration: SpokenAnswerConfiguration?
    @State private var preview = ""
    @State private var previewRevision = 0
    @State private var transcriptionAttempted = false
    @State private var error: String?
    @State private var busy = false
    @State private var owner = ""
    @State private var generation = -1
    @State private var task: Task<Void, Never>?
    @State private var epoch = 0
    @State private var canceled = false
    private var current: Bool { !capture.expired && model.session.canWrite && model.session.user?.id == owner && model.session.generation == generation }
    var body: some View {
        NavigationStack {
            ScrollView {
                VStack(alignment: .leading, spacing: 16) {
                    Text(originalPrompt).textSelection(.enabled)
                    if let instruction = turn.instructionText, !instruction.isEmpty { Text(instruction).font(.footnote).foregroundStyle(.secondary) }
                    if let clue = turn.clue, !clue.isEmpty, turn.instructionText?.contains(clue) != true { Text(clue).font(.footnote).foregroundStyle(.secondary) }
                    if let configuration, configuration.configurationRequired {
                        Text(SpokenCopy.text(9)).foregroundStyle(.secondary).accessibilityIdentifier("spoken-configuration-required")
                    }
                    if capture.phase == .recording {
                        Button(SpokenCopy.text(2)) { do { try capture.stop() } catch { self.error = SpokenCopy.text(13) } }
                            .accessibilityIdentifier("spoken-stop")
                        Text(SpokenCopy.text(10)).font(.footnote)
                    } else if capture.audio == nil, !canceled {
                        Button(SpokenCopy.text(1)) { task = Task { await capture.record() } }
                            .disabled(busy || !current || configuration?.configurationRequired != false || record?.mayUpload != true || capture.phase == .permission)
                            .accessibilityIdentifier("spoken-record")
                    }
                    if capture.audio != nil, capture.error == "storage" {
                        Button(SpokenCopy.text(20)) { do { try capture.stop(); error = nil } catch { self.error = SpokenCopy.text(13) } }
                            .accessibilityIdentifier("spoken-save")
                    }
                    if let bytes = capture.audio {
                        Button(player.playing ? SpokenCopy.text(16) : SpokenCopy.text(15)) {
                            guard live() else { return }; if player.playing { player.stop() } else { do { try player.play(bytes) } catch { self.error = SpokenCopy.text(13) } }
                        }.accessibilityIdentifier("spoken-play")
                        if record?.state != "completed" { Button(transcriptionAttempted && record?.state != "completed" ? AppL10n.text("coach.refresh") : SpokenCopy.text(4)) { if transcriptionAttempted { recover() } else { transcribe(bytes) } }
                            .disabled(busy || !current || record?.state == "completed")
                            .accessibilityIdentifier("spoken-transcribe") }
                    }
                    if record?.state == "completed" {
                        Text(SpokenCopy.text(5)).font(.caption).foregroundStyle(.secondary)
                        Text(record?.transcript ?? "").textSelection(.enabled).accessibilityIdentifier("spoken-original-transcript")
                        Text(SpokenCopy.text(6)).font(.caption).foregroundStyle(.secondary)
                        TextEditor(text: $preview).frame(minHeight: 100).overlay(RoundedRectangle(cornerRadius: 8).stroke(.separator)).accessibilityLabel(SpokenCopy.text(6)).accessibilityIdentifier("spoken-preview")
                        Button(SpokenCopy.text(7)) { apply() }.disabled(busy || !current).accessibilityIdentifier("spoken-apply")
                    }
                    if capture.audio != nil || capture.phase == .recording || capture.phase == .permission || busy {
                        Button(SpokenCopy.text(3), role: .destructive) { cancelRecording() }.accessibilityIdentifier("spoken-cancel")
                    }
                    if let message = error ?? capture.error.map({ $0 == "permission_denied" ? SpokenCopy.text(11) : SpokenCopy.text(13) }) {
                        Text(message).foregroundStyle(.secondary).accessibilityIdentifier("spoken-error")
                    }
                    #if targetEnvironment(simulator)
                    if ProcessInfo.processInfo.environment["KM_SPOKEN_SYNTHETIC_INPUT"] == "1" { Text(verbatim: "Synthetic AVAudioEngine input").font(.caption).foregroundStyle(.secondary) }
                    #endif
                    if busy { ProgressView().accessibilityLabel(SpokenCopy.text(17)) }
                    DisclosureGroup(SpokenCopy.text(18)) { Text(SpokenCopy.text(19)).font(.footnote) }
                }.padding()
            }
            .navigationTitle(SpokenCopy.text(0)).navigationBarTitleDisplayMode(.inline)
            .toolbar { ToolbarItem(placement: .cancellationAction) { Button(SpokenCopy.text(8)) { close(); dismiss() } } }
            .task { await open() }
            .onDisappear { close() }
            .onChange(of: capture.expired) { _, expired in if expired { expire() } }
            .onChange(of: preview) { _, text in
                if live(), current, let record, record.state == "completed" { do { try model.saveSpokenPreview(text, record: record, revision: previewRevision) } catch { self.error = SpokenCopy.text(13) } }
            }
            .onChange(of: model.session.generation) { _, _ in close(); dismiss() }
            .onChange(of: scenePhase) { _, next in if next != .active { close(); dismiss() } }
            .onReceive(NotificationCenter.default.publisher(for: AVAudioSession.interruptionNotification)) { _ in close(); dismiss() }
        }
    }
    private var originalPrompt: AttributedString {
        var text = AttributedString(turn.prompt ?? "")
        if turn.taskKind == "context_translation", let target = turn.targetText, let range = text.range(of: target) { text[range].font = .body.bold(); text[range].underlineStyle = .single }
        return text
    }
    private func open() async {
        owner = model.session.user?.id ?? ""; generation = model.session.generation
        let version = epoch
        do {
            let api = try model.api()
            configuration = try await api.spokenConfiguration()
            guard live(), current, !Task.isCancelled, version == epoch else { return }
            let value: SpokenAnswerRecord
            if turn.kind == "spoken_answer" { value = try await api.spokenRecord(id: turn.id) }
            else { value = try await api.spokenAction("start", id: UUID().uuidString, owner: owner, turnID: turn.id) }
            guard live(), current, !Task.isCancelled, version == epoch else { return }
            capture.identity(origin: model.session.serverURL, owner: owner, exercise: value.id)
            constrain(value)
            #if targetEnvironment(simulator)
            if ProcessInfo.processInfo.environment["KM_SPOKEN_SYNTHETIC_INPUT"] == "1", let seconds = ProcessInfo.processInfo.environment["KM_SPOKEN_SYNTHETIC_EXPIRY_SECONDS"].flatMap(Double.init), seconds > 0 { capture.constrainExpiry(Date().addingTimeInterval(seconds)) }
            #endif
            guard live() else { return }
            record = value; previewRevision = value.revision
            if let local = try model.spokenPreview(for: value), local.transcript == value.transcript, local.hasUnsavedEdits || local.revision == value.revision { previewRevision = local.revision; preview = local.preview }
            else { preview = value.preview; if value.state == "completed" { try model.saveSpokenPreview(value.preview, record: value, revision: value.revision) } }
            transcriptionAttempted = !value.mayUpload
            await model.loadCoach()
        } catch { if current, version == epoch { fail(error) } }
    }
    private func transcribe(_ audio: Data) {
        guard live(), let record, current, !busy else { return }
        let version = epoch
        busy = true; error = nil; transcriptionAttempted = true; player.stop()
        task = Task {
            do {
                let value = try await model.api().transcribeSpoken(id: record.id, owner: owner, audio: audio)
                guard live(), current, !Task.isCancelled, version == epoch else { return }
                constrain(value); guard live() else { return }; self.record = value; previewRevision = value.revision
            if let local = try model.spokenPreview(for: value), local.transcript == value.transcript, local.hasUnsavedEdits || local.revision == value.revision { previewRevision = local.revision; preview = local.preview }
            else { preview = value.preview; if value.state == "completed" { try model.saveSpokenPreview(value.preview, record: value, revision: value.revision) } }
            transcriptionAttempted = !value.mayUpload
            } catch { if current, version == epoch { fail(error) } }
            if current, version == epoch { busy = false }
        }
    }
    private func recover() {
        guard live(), let record, current, !busy else { return }
        let version = epoch; busy = true
        task = Task {
            do {
                let value = try await model.api().spokenRecord(id: record.id)
                guard live(), current, !Task.isCancelled, version == epoch else { return }
                constrain(value); guard live() else { return }; self.record = value; previewRevision = value.revision; preview = value.preview; transcriptionAttempted = !value.mayUpload
            } catch { if current, version == epoch { fail(error) } }
            if current, version == epoch { busy = false }
        }
    }
    private func apply() {
        guard live(), let record, current, !busy else { return }
        let version = epoch
        busy = true
        task = Task {
            do {
                guard model.coachAnswerDraft(for: record.turnID).trimmingCharacters(in: .whitespacesAndNewlines).isEmpty else { error = SpokenCopy.text(12); busy = false; return }
                let value = try await model.api().spokenAction("draft", id: record.id, owner: owner, preview: preview, revision: previewRevision)
                guard live(), current, !Task.isCancelled, version == epoch else { return }
                constrain(value); guard live() else { return }; self.record = value; previewRevision = value.revision
                try model.saveSpokenPreview(preview, record: value, revision: value.revision)
                try model.saveCoachAnswerDraft(try value.applying(to: model.coachAnswerDraft(for: value.turnID)), for: value.turnID)
                close(); dismiss()
            } catch { if current, version == epoch { fail(error); busy = false } }
        }
    }
    private func cancelRecording() {
        let saved = record; let version = epoch + 1
        close(); canceled = true; record = nil; preview = ""
        do { if let saved {try model.removeSpokenPreview(for: saved.id)};try capture.cancel() } catch { self.error = SpokenCopy.text(13) }
        guard let saved, current else { return }
        busy = true
        task = Task {
            do { _ = try await model.api().spokenAction("cancel", id: saved.id, owner: owner) }
            catch { if current, version == epoch { fail(error) } }
            if current, version == epoch { busy = false }
        }
    }
    private func constrain(_ value: SpokenAnswerRecord) {
        let formatter = ISO8601DateFormatter(); formatter.formatOptions.insert(.withFractionalSeconds)
        if let date = formatter.date(from: value.expiresAt) ?? ISO8601DateFormatter().date(from: value.expiresAt) { capture.constrainExpiry(date) }
    }
    private func live() -> Bool {
        guard capture.enforceExpiry() else { expire(); return false }
        return true
    }
    private func expire() {
        epoch += 1; task?.cancel(); task = nil; player.stop()
        if model.session.user?.id == owner, model.session.generation == generation, let record { model.forgetSpokenPreview(for: record.id) }
        record = nil; preview = ""; previewRevision = 0; busy = false; canceled = true
    }
    private func close() {
        epoch += 1; task?.cancel(); task = nil; player.stop(); capture.close(); busy = false
        if model.session.user?.id == owner, model.session.generation == generation, let record { model.forgetSpokenPreview(for: record.id) }
        record = nil; preview = ""; previewRevision = 0
    }
    private func fail(_ error: Error) {
        self.error = SpokenCopy.text(13)
        if case APIError.http(401) = error { model.session.rejectUnauthorized(); model.resetSessionContent() }
    }
}

// Same five-language copy contract as the web flow; no system locale changes.
enum SpokenCopy {
    static func text(_ index: Int) -> String {
        let language = Bundle.main.preferredLocalizations.first?.split(separator: "-").first.map(String.init) ?? "en"
        return (values[language] ?? values["en"]!)[index]
    }
    private static let values: [String: [String]] = [
        "en": ["Spoken answer","Record","Stop recording","Delete recording","Transcribe","Original transcription","Edited preview","Apply to answer draft","Close","Transcription needs configuration. You can type your answer.","Recording · up to 30 seconds","Microphone access was denied. You can type your answer.","Your answer draft already contains text. Keep it or copy the preview.","Could not complete this step. Your typed answer is available.","Meaning and grammar only; no pronunciation or CEFR score.","Play recording","Stop playback","Working","About transcription","Your recording is sent to the server and, only when configured, OpenAI. Recording and transcription are kept separately from your edits for up to 24 hours. Apply and Check are separate actions. Meaning and grammar only; no pronunciation or CEFR score.","Save recording"],
        "de": ["Gesprochene Antwort","Aufnehmen","Aufnahme stoppen","Aufnahme löschen","Transkribieren","Originaltranskript","Bearbeitete Vorschau","In Antwortentwurf übernehmen","Schließen","Transkription muss eingerichtet werden. Du kannst deine Antwort schreiben.","Aufnahme · bis zu 30 Sekunden","Mikrofonzugriff abgelehnt. Du kannst deine Antwort schreiben.","Dein Antwortentwurf enthält bereits Text. Behalte ihn oder kopiere die Vorschau.","Dieser Schritt ist fehlgeschlagen. Du kannst deine Antwort schreiben.","Nur Bedeutung und Grammatik; keine Aussprache- oder CEFR-Bewertung.","Aufnahme abspielen","Wiedergabe stoppen","Wird bearbeitet","Über die Transkription","Deine Aufnahme wird an den Server und nur nach Einrichtung an OpenAI gesendet. Aufnahme und Transkript bleiben bis zu 24 Stunden getrennt von deinen Änderungen gespeichert. Übernehmen und Prüfen sind separate Aktionen. Nur Bedeutung und Grammatik; keine Aussprache- oder CEFR-Bewertung.","Aufnahme speichern"],
        "ru": ["Устный ответ","Записать","Остановить запись","Удалить запись","Расшифровать","Исходная расшифровка","Редактируемый текст","Вставить в черновик ответа","Закрыть","Для расшифровки нужна настройка. Можно написать ответ.","Запись · до 30 секунд","Доступ к микрофону запрещён. Можно написать ответ.","В черновике уже есть текст. Оставьте его или скопируйте расшифровку.","Не удалось выполнить шаг. Можно написать ответ.","Только смысл и грамматика; без оценки произношения и CEFR.","Прослушать запись","Остановить воспроизведение","Обработка","О расшифровке","Запись отправляется на сервер и только после настройки — в OpenAI. Запись и исходный текст хранятся отдельно от правок до 24 часов. Вставка и проверка выполняются отдельно. Оценки произношения и CEFR нет.","Сохранить запись"],
        "es": ["Respuesta oral","Grabar","Detener grabación","Eliminar grabación","Transcribir","Transcripción original","Vista editable","Aplicar al borrador","Cerrar","La transcripción necesita configuración. Puedes escribir.","Grabando · hasta 30 segundos","Micrófono denegado. Puedes escribir.","El borrador ya contiene texto. Consérvalo o copia el texto.","No se pudo completar. Puedes escribir.","Solo sentido y gramática; sin nota de pronunciación ni MCER.","Escuchar grabación","Detener reproducción","Procesando","Sobre la transcripción","La grabación se envía al servidor y, solo tras configurar, a OpenAI. El audio y la transcripción se conservan separados de tus cambios hasta 24 horas. Aplicar y comprobar son acciones separadas. Sin nota de pronunciación ni MCER.","Guardar grabación"],
        "fr": ["Réponse orale","Enregistrer","Arrêter l’enregistrement","Supprimer l’enregistrement","Transcrire","Transcription originale","Aperçu modifiable","Appliquer au brouillon","Fermer","La transcription doit être configurée. Tu peux écrire.","Enregistrement · 30 secondes maximum","Microphone refusé. Tu peux écrire.","Le brouillon contient déjà du texte. Garde-le ou copie l’aperçu.","Cette étape a échoué. Tu peux écrire.","Sens et grammaire seulement ; aucune note de prononciation ou de CECR.","Écouter l’enregistrement","Arrêter la lecture","Traitement","À propos de la transcription","L’enregistrement est envoyé au serveur et, après configuration, à OpenAI. L’audio et la transcription sont conservés séparément des modifications pendant 24 heures maximum. Appliquer et vérifier sont deux actions séparées. Aucune note de prononciation ou de CECR.","Enregistrer la copie"]
    ]
}
