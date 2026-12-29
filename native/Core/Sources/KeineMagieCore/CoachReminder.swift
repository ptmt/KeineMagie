import Foundation

/// A rolling series of one-shot reminders allows removing only today's
/// notification after practice. Refresh the series on every foreground visit.
public struct CoachReminder: Codable, Sendable {
    public var enabled = false
    public var minuteOfDay = 18 * 60
    public var lastPractice: Date?
    public let token: UUID

    public init() { token = UUID() }

    public func dates(now: Date, timeZone: TimeZone) -> [DateComponents] {
        guard enabled, (0..<1440).contains(minuteOfDay) else { return [] }
        var calendar = Calendar(identifier: .gregorian)
        calendar.timeZone = timeZone
        let today = calendar.startOfDay(for: now)
        let practiced = lastPractice.map { calendar.isDate($0, inSameDayAs: now) } == true
        return (0..<30).compactMap { offset in
            guard offset != 0 || !practiced,
                  let day = calendar.date(byAdding: .day, value: offset, to: today),
                  let time = calendar.date(bySettingHour: minuteOfDay / 60, minute: minuteOfDay % 60,
                                           second: 0, of: day, matchingPolicy: .nextTime, repeatedTimePolicy: .first),
                  calendar.isDate(time, inSameDayAs: day), time > now else { return nil }
            // Floating civil time follows the device when the user travels.
            return calendar.dateComponents([.year, .month, .day, .hour, .minute], from: time)
        }
    }
}
