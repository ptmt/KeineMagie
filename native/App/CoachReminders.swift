import SwiftUI
import CryptoKit
import UserNotifications
import KeineMagieCore

@MainActor @Observable
final class CoachReminders: NSObject, UNUserNotificationCenterDelegate {
    private static let prefix = "coach.practice."
    private let center = UNUserNotificationCenter.current()
    private var preferenceKey: String?
    private var plan = CoachReminder()
    private var tappedID: String?
    private(set) var denied = false
    private(set) var asking = false
    private(set) var failed = false
    @ObservationIgnored private var pendingUpdate: Task<Void, Never>?

    override init() {
        super.init()
        center.delegate = self
    }

    var enabled: Bool { plan.enabled }
    var ready: Bool { preferenceKey != nil && !asking }
    var time: Date {
        get {
            // Use a fixed, ordinary day so the picker can represent even a
            // local time which is skipped on this year's DST transition.
            let calendar = Calendar.current
            let day = Date(timeIntervalSinceReferenceDate: 0)
            return calendar.date(bySettingHour: plan.minuteOfDay / 60, minute: plan.minuteOfDay % 60,
                                 second: 0, of: day) ?? day
        }
        set {
            let calendar = Calendar.current
            plan.minuteOfDay = calendar.component(.hour, from: newValue) * 60 + calendar.component(.minute, from: newValue)
            save()
        }
    }

    func bind(owner: String?) {
        let key = owner.map { "coach.reminder." + Data(SHA256.hash(data: Data($0.utf8))).base64EncodedString() }
        if preferenceKey != key {
            preferenceKey = key
            plan = key.flatMap { UserDefaults.standard.data(forKey: $0) }
                .flatMap { try? JSONDecoder().decode(CoachReminder.self, from: $0) } ?? CoachReminder()
            #if targetEnvironment(simulator)
            let environment = ProcessInfo.processInfo.environment
            if !plan.enabled, environment["KM_SIMULATOR_SESSION_FIXTURE"] == "coach-next",
               let raw = environment["KM_SIMULATOR_REMINDER_MINUTE"], let minute = Int(raw),
               (0..<1440).contains(minute) { plan.minuteOfDay = minute }
            #endif
            denied = false
            asking = false
        }
        if !shouldOpenCoach { tappedID = nil }
        refresh()
    }

    func setEnabled(_ enabled: Bool) {
        guard ready else { return }
        guard enabled else {
            plan.enabled = false
            tappedID = nil
            save()
            return
        }
        asking = true
        failed = false
        let key = preferenceKey
        Task {
            defer { if preferenceKey == key { asking = false } }
            do {
                let allowed = try await center.requestAuthorization(options: [.alert, .sound])
                guard preferenceKey == key else { return }
                denied = !allowed
                plan.enabled = allowed
                save()
            } catch {
                if preferenceKey == key { failed = true }
            }
        }
    }

    func recordPractice(_ date: Date?) {
        guard preferenceKey != nil, let date, date > (plan.lastPractice ?? .distantPast) else { return }
        plan.lastPractice = date
        if enabled { save() }
    }

    private func save() {
        guard let preferenceKey else { return }
        UserDefaults.standard.set(try? JSONEncoder().encode(plan), forKey: preferenceKey)
        refresh()
    }

    func refresh() {
        // Serialize edits behind any add already in flight, so disabling or
        // signing out always wins even when iOS finishes an older add late.
        let previous = pendingUpdate
        previous?.cancel()
        failed = false
        pendingUpdate = Task {
            await previous?.value
            guard !Task.isCancelled else { return }
            do { try await reconcile() }
            catch { if !Task.isCancelled { failed = true } }
        }
    }

    private var series: String { Self.prefix + plan.token.uuidString + "." }

    private func reconcile() async throws {
        if enabled || denied {
            let status = await center.notificationSettings().authorizationStatus
            try Task.checkCancellation()
            denied = status == .denied || status == .notDetermined
        }
        let now = Date()
        let dates = denied ? [] : plan.dates(now: now, timeZone: .current)
        let requests = await center.pendingNotificationRequests()
        let delivered = await center.deliveredNotifications()
        try Task.checkCancellation()
        let pending = requests.filter { $0.identifier.hasPrefix(Self.prefix) }
        let practiced = plan.lastPractice.map { Calendar.current.isDate($0, inSameDayAs: now) } == true
        let obsolete = delivered.map(\.request.identifier).filter {
            $0.hasPrefix(Self.prefix) && (dates.isEmpty || practiced || !$0.hasPrefix(series))
        }
        if !obsolete.isEmpty { center.removeDeliveredNotifications(withIdentifiers: obsolete) }

        let desired = dates.map { date in
            let id = series + "\(date.year!)-\(date.month!)-\(date.day!)"
            let content = UNMutableNotificationContent()
            content.title = AppL10n.text("feature.coach")
            content.body = AppL10n.text("coach.reminder.body")
            content.sound = .default
            let trigger = UNCalendarNotificationTrigger(dateMatching: date, repeats: false)
            return UNNotificationRequest(identifier: id, content: content, trigger: trigger)
        }
        let ids = Set(desired.map(\.identifier))
        let stale = pending.map(\.identifier).filter { !ids.contains($0) }
        if !stale.isEmpty { center.removePendingNotificationRequests(withIdentifiers: stale) }
        for request in desired {
            try Task.checkCancellation()
            if let old = pending.first(where: { $0.identifier == request.identifier }),
               old.trigger == request.trigger, old.content.title == request.content.title,
               old.content.body == request.content.body { continue }
            try await center.add(request)
        }
    }

    var shouldOpenCoach: Bool {
        enabled && preferenceKey != nil && tappedID?.hasPrefix(series) == true
    }
    func didOpenCoach() { tappedID = nil }

    nonisolated func userNotificationCenter(_ center: UNUserNotificationCenter,
                                           didReceive response: UNNotificationResponse,
                                           withCompletionHandler completion: @escaping @Sendable () -> Void) {
        let id = response.actionIdentifier == UNNotificationDefaultActionIdentifier
            ? response.notification.request.identifier : nil
        // UIKit restores the scene from the completion callback. Both routing
        // and completion must run on the main actor, including on cold launch.
        Task { @MainActor in
            if let id { tappedID = id }
            completion()
        }
    }

}

struct CoachReminderSection: View {
    @Environment(CoachReminders.self) private var reminders
    @Environment(\.openURL) private var openURL

    var body: some View {
        @Bindable var reminders = reminders
        Section {
            Toggle("coach.reminder.daily", isOn: Binding(get: { reminders.enabled }, set: reminders.setEnabled))
                .disabled(!reminders.ready)
                .accessibilityIdentifier("coach-reminder-toggle")
            if reminders.enabled {
                DatePicker("coach.reminder.time", selection: $reminders.time, displayedComponents: .hourAndMinute)
                    .accessibilityIdentifier("coach-reminder-time")
            }
            if reminders.denied {
                Button("coach.reminder.settings") {
                    if let url = URL(string: UIApplication.openNotificationSettingsURLString) { openURL(url) }
                }.accessibilityIdentifier("coach-reminder-settings")
            }
            if reminders.failed {
                Text("coach.reminder.failed").foregroundStyle(.secondary)
                if reminders.enabled { Button("preview.retry") { reminders.refresh() } }
            }
        } header: {
            Text("feature.coach")
        } footer: {
            Text(reminders.denied ? "coach.reminder.denied" : "coach.reminder.detail")
        }
    }
}
