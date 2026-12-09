#if targetEnvironment(simulator)
import SwiftUI
import AuthenticationServices
import KeineMagieCore

/// Explicit opt-in rendered acceptance seam. No network, Keychain, or real session issuance.
final class AppleDraftWriteGate: @unchecked Sendable {
    private let condition = NSCondition()
    private var released = false
    func hold(_ value: TranslationOutbox) {
        // Block only the final typed snapshot; blocking every keystroke exhausts
        // Swift's cooperative executor and tests the fixture rather than the UI.
        guard value.draft == "Frisch Привет café 🧪 漢字 e\u{301}" else { return }
        condition.lock()
        while !released { condition.wait() }
        condition.unlock()
    }
    func release() { condition.lock(); released = true; condition.broadcast(); condition.unlock() }
}

@MainActor @Observable final class SimulatorAppleAcceptance {
    static let shared = SimulatorAppleAcceptance()
    static var enabled: Bool { ProcessInfo.processInfo.environment["KM_SIMULATOR_SESSION_FIXTURE"] == "apple-acceptance" }
    let writes = AppleDraftWriteGate()
    var controllers: [ASAuthorizationController] = []
    var challenges = 0
    var exchanges = 0
    var tokenWrites = 0
    var identityWrites = 0
    var phase: ScenePhase = .active
    var overridePhase = false
    var challenge: CheckedContinuation<AuthResponse, Never>?
    var exchange: CheckedContinuation<AuthResponse, Never>?
    var anchor: UIWindow?
    var useSecondaryAnchor = false
    var secondaryAnchor: UIWindow?
    var real: Bool { ProcessInfo.processInfo.environment["KM_APPLE_REAL_PRESENTATION"] == "1" }
    @ObservationIgnored weak var coordinator: AppleLoginCoordinator?
    var ownerBindings = 0
    var anchorState = "none"

    // Bind only after SwiftUI mounts the actual State owner. live() may be called
    // for discarded speculative View values; the factory must never bind those.
    func bind(_ owner: AppleLoginCoordinator) {
        if coordinator !== owner { ownerBindings += 1 }
        coordinator = owner
    }
    func makeCoordinator() -> AppleLoginCoordinator {
        AppleLoginCoordinator(anchorProvider: { self.anchor }, anchorIsEligible: { AppleLoginCoordinator.isEligible($0) }, perform: { controller in
            self.controllers.append(controller)
            print("KM_APPLE_ACCEPTANCE presenter=\(self.real ? "REAL" : "SYNTHETIC")")
            if self.real { controller.performRequests() }
        })
    }
    func start(_ session: SessionController, window: UIWindow? = nil, taps: Int = 1) {
        anchor = window ?? UIApplication.shared.connectedScenes.compactMap { $0 as? UIWindowScene }.flatMap(\.windows).first(where: \.isKeyWindow)
        if useSecondaryAnchor, let scene = anchor?.windowScene {
            let window = UIWindow(windowScene: scene)
            window.windowLevel = .init(rawValue: -1)
            window.rootViewController = UIViewController()
            window.isHidden = false
            secondaryAnchor = window; anchor = window
        }
        anchorState = anchor.map { AppleLoginCoordinator.isEligible($0) ? "eligible" : "ineligible" } ?? "none"
        guard let coordinator else { return }
        for _ in 0..<taps { Task { await coordinator.signIn(session: session, anchor: self.anchor) } }
    }
    func send(_ request: URLRequest) async -> AuthResponse {
        switch request.url?.path {
        case "/v1/auth/apple/challenge":
            challenges += 1
            return await withCheckedContinuation { challenge = $0 }
        case "/v1/auth/apple":
            exchanges += 1
            return await withCheckedContinuation { exchange = $0 }
        default: return AuthResponse(data: Data("{}".utf8), status: 404)
        }
    }
    func releaseChallenge() {
        challenge?.resume(returning: AuthResponse(data: Data(#"{"challenge_id":"synthetic","nonce":"synthetic-nonce","state":"synthetic-state"}"#.utf8), status: 200)); challenge = nil
    }
    func releaseExchange() {
        exchange?.resume(returning: AuthResponse(data: Data(#"{"session_token":"synthetic-only","user":{"id":"synthetic-owner"},"expires_at":"2099-12-01T12:00:00Z"}"#.utf8), status: 200)); exchange = nil
    }
    func callback(old: Bool) {
        guard let controller = old ? controllers.first : controllers.last else { return }
        coordinator?.receivedCredential(controller: controller, identityToken: "synthetic-not-an-Apple-token", state: "synthetic-state")
        coordinator?.authorizationController(controller: controller, didCompleteWithError: ASAuthorizationError(.canceled))
    }
}

struct AppleAcceptanceScene: ViewModifier {
    @Environment(\.scenePhase) private var actual
    @State private var visible = true
    @ViewBuilder func body(content: Content) -> some View {
        if SimulatorAppleAcceptance.enabled {
            VStack(spacing: 0) {
                Button(action: { visible.toggle() }) { Text(verbatim: visible ? "Remove root" : "Restore root") }.font(.caption2)
                AppleAcceptanceControls()
                if visible {
                    content.environment(\.scenePhase, SimulatorAppleAcceptance.shared.overridePhase ? SimulatorAppleAcceptance.shared.phase : actual)
                } else { Text(verbatim: "Synthetic root removed") }
            }
        } else { content }
    }
}

struct AppleAcceptanceControls: View {
    @Environment(AppModel.self) private var model
    private var f: SimulatorAppleAcceptance { .shared }
    private func control(_ title: String, action: @escaping () -> Void) -> some View {
        Button(action: action) { Text(verbatim: title) }
    }
    var body: some View {
        VStack(spacing: 2) {
            Text(verbatim: f.real ? "REAL Apple presenter / SYNTHETIC transport" : "SYNTHETIC presenter / transport").font(.caption2)
            Text(verbatim: "\(model.session.phase) g\(model.session.generation) c\(f.challenges) p\(f.controllers.count) e\(f.exchanges) t\(f.tokenWrites) i\(f.identityWrites) owner\(f.ownerBindings) anchor=\(f.anchorState)")
                .font(.caption2).accessibilityIdentifier("apple-status")
            HStack {
                control("Burst") { f.start(model.session, taps: 8) }
                control("Challenge") { f.releaseChallenge() }
                control("Old callback") { f.callback(old: true) }
                control("Credential") { f.callback(old: false) }
            }
            HStack {
                control("Exchange") { f.releaseExchange() }
                control("Inactive") { f.overridePhase = true; f.phase = .inactive }
                control("Active") { f.overridePhase = true; f.phase = .active }
                control("Actual scene") { f.overridePhase = false }
                control("Background") { f.overridePhase = true; f.phase = .background }
            }
            HStack {
                control("Secondary window") { f.useSecondaryAnchor = true }
                control("Detach now") {
                    f.secondaryAnchor?.isHidden = true
                    f.secondaryAnchor?.windowScene = nil
                    f.anchorState = f.secondaryAnchor?.windowScene == nil ? "detached" : "associated"
                }
                control("Attached") { f.useSecondaryAnchor = false }
                control("Release writes") { f.writes.release() }
            }
        }.font(.system(size: 10)).buttonStyle(.bordered).background(.regularMaterial)
    }
}
#endif
