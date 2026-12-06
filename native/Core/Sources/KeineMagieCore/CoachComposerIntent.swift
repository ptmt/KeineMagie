/// The composer answers an owned exercise unless a photo makes it a message.
public enum CoachComposerIntent {
    public static func answerTurnID(_ ownedTurnID: String?, hasPhoto: Bool) -> String? {
        hasPhoto ? nil : ownedTurnID
    }
}
