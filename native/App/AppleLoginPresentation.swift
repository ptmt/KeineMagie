import SwiftUI
import AuthenticationServices

extension AppleLoginCoordinator {
    static func live() -> AppleLoginCoordinator {
        #if targetEnvironment(simulator)
        if SimulatorAppleAcceptance.enabled { return SimulatorAppleAcceptance.shared.makeCoordinator() }
        #endif
        return AppleLoginCoordinator(anchorProvider: {
            UIApplication.shared.connectedScenes.compactMap { $0 as? UIWindowScene }
                .filter { $0.activationState == .foregroundActive }
                .flatMap(\.windows).first(where: \.isKeyWindow)
        }, anchorIsEligible: { Self.isEligible($0) })
    }

    /// Recheck after the suspended challenge, before asking Apple to present.
    static func isEligible(_ window: UIWindow) -> Bool {
        guard !window.isHidden, window.alpha > 0, let scene = window.windowScene,
              scene.activationState == .foregroundActive,
              scene.windows.contains(where: { $0 === window }) else { return false }
        return true
    }
}

/// Apple's own branded control; coordinator handles the asynchronous challenge before authorization.
struct NativeAppleButton: UIViewRepresentable {
    let action: (UIWindow) -> Void
    func makeUIView(context: Context) -> ASAuthorizationAppleIDButton {
        let button = ASAuthorizationAppleIDButton(type: .signIn, style: .black)
        button.cornerRadius = 10
        button.addAction(UIAction { [weak button] _ in
            guard let window = button?.window, window.windowScene?.activationState == .foregroundActive else { return }
            #if targetEnvironment(simulator)
            if SimulatorAppleAcceptance.enabled { SimulatorAppleAcceptance.shared.anchor = window }
            #endif
            action(window)
        }, for: .touchUpInside)
        return button
    }
    func updateUIView(_ uiView: ASAuthorizationAppleIDButton, context: Context) {}
}
