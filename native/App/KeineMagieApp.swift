import SwiftUI
import KeineMagieCore

@main
struct KeineMagieApp: App {
    @State private var model = AppModel()
    @State private var reminders = CoachReminders()
    var body: some Scene {
        WindowGroup {
            RootView().tint(.indigo)
                #if targetEnvironment(simulator)
                .modifier(AppleAcceptanceScene())
                #endif
                .environment(model)
                .environment(reminders)
        }
    }
}

struct RootView: View {
    @Environment(AppModel.self) private var model
    @Environment(\.scenePhase) private var scenePhase
    @Environment(CoachReminders.self) private var reminders
    private var reminderOwner: String? {
        guard model.session.phase == .signedIn, let id = model.session.user?.id else { return nil }
        return model.session.serverURL + "\u{0}" + id
    }
    @State private var showSettings = false
    @State private var started = false
    @State private var enteredBackground = false
    @State private var apple = AppleLoginCoordinator.live()
    var body: some View {
        Group {
            if model.session.phase == .signedIn {
                MainTabsView(showSettings: $showSettings)
            } else {
                NavigationStack {
                    LoginGate(apple: apple)
                        .navigationTitle(ProductIdentity.displayName)
                        .navigationBarTitleDisplayMode(.inline)
                        .toolbar {
                            ToolbarItem(placement: .topBarTrailing) {
                                Button("Einstellungen", systemImage: "gearshape") { showSettings = true }
                                    .disabled(model.session.phase == .loggingOut)
                            }
                        }
                }
            }
        }
        // Destination closures retain original job values independently of AppModel.
        // Replace ALL tab-owned navigation stacks at the identity boundary.
        .id(model.session.generation)
        #if targetEnvironment(simulator)
        .preferredColorScheme(SimulatorAppearance.colorScheme)
        #endif
        .sheet(isPresented: $showSettings) { SettingsView() }
        .task {
            #if targetEnvironment(simulator)
            SubscriptionTrace.event("root-task-start started=\(started) generation=\(model.session.generation)")
            defer { SubscriptionTrace.event("root-task-end cancelled=\(Task.isCancelled) generation=\(model.session.generation) writable=\(model.session.canWrite)") }
            #endif
            guard !started else { return }
            started = true
            await model.session.restore()
            if reminderOwner == nil { reminders.bind(owner: nil) }
        }
        .onChange(of: reminderOwner) { _, owner in reminders.bind(owner: owner) }
        .onChange(of: model.coach?.latestPractice) { _, practice in reminders.recordPractice(practice) }
        .onReceive(NotificationCenter.default.publisher(for: UIApplication.significantTimeChangeNotification)) { _ in
            if reminders.enabled { reminders.refresh() }
        }
        #if targetEnvironment(simulator)
        .onAppear {
            if SimulatorAppleAcceptance.enabled { SimulatorAppleAcceptance.shared.bind(apple) }
        }
        #endif
        .onDisappear { apple.cancel() }
        .onChange(of: model.session.generation) { _, _ in
            #if targetEnvironment(simulator)
            SubscriptionTrace.event("generation=\(model.session.generation)")
            #endif
            apple.sessionChanged(); model.resetSessionContent(); model.loadShortcuts(); model.loadTranslationOutbox() }
        .onChange(of: model.session.phase) { _, phase in
            if phase != .signedIn { model.resetSessionContent() }
            model.loadShortcuts()
            model.loadTranslationOutbox()
        }
        .onChange(of: scenePhase) { _, phase in
            model.translationForeground = phase == .active
            if phase == .background { enteredBackground = true; apple.cancel() }
            if phase == .active && enteredBackground {
                enteredBackground = false
                if reminders.enabled || reminders.denied { reminders.refresh() }
                if started && model.session.phase == .signedIn {
                    Task { await model.session.restore() }
                }
            }
        }
    }
}

struct LoginGate: View {
    @Environment(AppModel.self) private var model
    let apple: AppleLoginCoordinator
    private var session: SessionController { model.session }
    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 0) {
                #if targetEnvironment(simulator)
                if SimulatorAppleAcceptance.enabled {
                    NavigationLink { Text(verbatim: "Synthetic destination detail").accessibilityIdentifier("apple-destination") } label: { Text(verbatim: "Synthetic destination") }
                }
                #endif
                Text("outbox.local").font(.headline)
                TextEditor(text: Binding(get: { model.draft }, set: { model.draft = $0 }))
                    .frame(minHeight: 120).accessibilityIdentifier("translator-input")
                if model.outboxStorageError { Text("outbox.storage").foregroundStyle(.red) }
                Text("outbox.unassigned").font(.caption).foregroundStyle(.secondary)
                FeatureRow("feature.translator", systemImage: "character.bubble")
                FeatureRow("feature.dictation", systemImage: "waveform")
                FeatureRow("feature.podcasts", systemImage: "headphones")
                FeatureRow("feature.coach", systemImage: "bubble.left.and.bubble.right")
            }.padding(.horizontal, 24).padding(.top, 32)
                .frame(maxWidth: 600).frame(maxWidth: .infinity)
        }
        .task { model.loadTranslationOutbox() }
        .safeAreaInset(edge: .bottom) {
            VStack(alignment: .leading, spacing: 16) {
                if let message = session.message { ErrorNotice(text: message) }
                switch session.phase {
                case .signedOut:
                    NativeAppleButton { window in Task { await apple.signIn(session: session, anchor: window) } }
                        .frame(height: 50)
                case .offline:
                    Label("Sitzung nicht bestätigt", systemImage: "wifi.exclamationmark").font(.headline)
                    Button("Sitzung erneut prüfen") { Task { await session.restore() } }
                        .buttonStyle(.borderedProminent)
                    Button("Lokal abmelden / Widerruf versuchen", role: .destructive) { Task { await model.logout() } }
                case .restoring:
                    ProgressView("Sitzung wird geprüft …")
                case .preparing:
                    ProgressView("Sichere Apple-Anmeldung wird vorbereitet …")
                    Button("Abbrechen") { apple.cancel() }
                case .authorizing:
                    ProgressView("Apple-Anmeldung bestätigen …")
                    Button("Abbrechen") { apple.cancel() }
                case .exchanging:
                    ProgressView("Anmeldung wird beim Server bestätigt …")
                    Button("Abbrechen") { apple.cancel() }
                case .loggingOut:
                    ProgressView("Sitzung wird widerrufen …")
                case .signedIn:
                    EmptyView()
                }
            }.padding(24).frame(maxWidth: 600, alignment: .leading).frame(maxWidth: .infinity)
                .background(.bar)
        }
    }
}

private struct FeatureRow: View {
    let title: LocalizedStringKey
    let systemImage: String
    init(_ title: LocalizedStringKey, systemImage: String) {
        self.title = title
        self.systemImage = systemImage
    }
    var body: some View {
        Label { Text(title).font(.title3.weight(.medium)) } icon: {
            Image(systemName: systemImage).font(.title2).frame(width: 36).accessibilityHidden(true)
        }
        .padding(.vertical, 22)
        .frame(maxWidth: .infinity, alignment: .leading)
        .accessibilityElement(children: .combine)
    }
}

struct ErrorNotice: View {
    let text: String
    var body: some View {
        Label(text, systemImage: "exclamationmark.triangle")
            .font(.callout).foregroundStyle(.red)
            .frame(maxWidth: .infinity, alignment: .leading)
            .accessibilityAddTraits(.isStaticText)
    }
}
