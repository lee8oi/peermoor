package event

// The closed set of slice event-type names (§2.4). Naming rule:
// "subject.verb", lower-case ASCII, dot-separated, verb in past tense
// (or a noun for a transaction). A shipped name is permanent: never
// renamed, never reused.
const (
	// Presence and movement
	TypeSessionConnected    = "session.connected"
	TypeSessionDisconnected = "session.disconnected"
	TypeRoomEntered         = "room.entered"
	TypeRoomLeft            = "room.left"

	// Talk
	TypeChatSpoken     = "chat.spoken"
	TypeChatWhispered  = "chat.whispered"
	TypePageSent       = "page.sent"
	TypeChannelSpoken  = "channel.spoken" // D10b
	TypeMailSent       = "mail.sent"      // D11a
	TypeEmotePerformed = "emote.performed"
	TypeNoticePosted   = "notice.posted"

	// Links
	TypeLinkAnnounced = "link.announced"
	TypeLinkWithdrawn = "link.withdrawn"

	// Combat
	TypeCombatStarted      = "combat.started"
	TypeCombatDamage       = "combat.damage"
	TypeCombatMiss         = "combat.miss"
	TypeCombatEnded        = "combat.ended"
	TypeCharacterDied      = "character.died"
	TypeCharacterRespawned = "character.respawned"

	// Character progress
	TypeCharacterXPGained = "character.xp_gained"
	TypeCharacterLevelUp  = "character.level_up"

	// Items and trade
	TypeItemDropped     = "item.dropped"
	TypeItemAcquired    = "item.acquired"
	TypeItemUsed        = "item.used"
	TypeShopTransaction = "shop.transaction"

	// World
	TypeDoorChanged = "door.changed"

	// Quests (Q3a §9.3)
	TypeQuestAccepted     = "quest.accepted"
	TypeQuestStepAdvanced = "quest.step_advanced"
	TypeQuestCompleted    = "quest.completed"
	TypeQuestAbandoned    = "quest.abandoned"
)

// allTypes is the canonical ordered list of the 30 §2.4 names.
var allTypes = []string{
	TypeSessionConnected,
	TypeSessionDisconnected,
	TypeRoomEntered,
	TypeRoomLeft,
	TypeChatSpoken,
	TypeChatWhispered,
	TypePageSent,
	TypeChannelSpoken,
	TypeMailSent,
	TypeEmotePerformed,
	TypeNoticePosted,
	TypeLinkAnnounced,
	TypeLinkWithdrawn,
	TypeCombatStarted,
	TypeCombatDamage,
	TypeCombatMiss,
	TypeCombatEnded,
	TypeCharacterDied,
	TypeCharacterRespawned,
	TypeCharacterXPGained,
	TypeCharacterLevelUp,
	TypeItemDropped,
	TypeItemAcquired,
	TypeItemUsed,
	TypeShopTransaction,
	TypeDoorChanged,
	TypeQuestAccepted,
	TypeQuestStepAdvanced,
	TypeQuestCompleted,
	TypeQuestAbandoned,
}

// Types returns the closed set of §2.4 event-type names in doc order.
func Types() []string {
	out := make([]string, len(allTypes))
	copy(out, allTypes)
	return out
}

// audience is the fixed per-type audience table (§2.3–§2.4). Audience
// is part of the event contract: every view must agree on it.
var audience = map[string]Audience{
	TypeSessionConnected:    AudienceRoom, // §4.14.3: others "<name> appears.", actor "—"
	TypeSessionDisconnected: AudienceRoom,
	TypeRoomEntered:         AudienceRoom,
	TypeRoomLeft:            AudienceRoom,
	TypeChatSpoken:          AudienceRoom,
	TypeChatWhispered:       AudienceRoom,    // D8
	TypePageSent:            AudienceSubject, // D9a
	TypeChannelSpoken:       AudienceChannel, // D10b
	TypeMailSent:            AudienceSubject, // D11a
	TypeEmotePerformed:      AudienceRoom,
	TypeNoticePosted:        AudienceWorld,
	TypeLinkAnnounced:       AudienceWorld,
	TypeLinkWithdrawn:       AudienceWorld,
	TypeCombatStarted:       AudienceRoom,
	TypeCombatDamage:        AudienceRoom,
	TypeCombatMiss:          AudienceRoom,
	TypeCombatEnded:         AudienceRoom,
	TypeCharacterDied:       AudienceRoom,
	TypeCharacterRespawned:  AudienceRoom,
	TypeCharacterXPGained:   AudienceActor, // self view only
	TypeCharacterLevelUp:    AudienceRoom,
	TypeItemDropped:         AudienceRoom,
	TypeItemAcquired:        AudienceActor, // self view only
	TypeItemUsed:            AudienceRoom,  // D6a §4.15.4
	TypeShopTransaction:     AudienceRoom,
	TypeDoorChanged:         AudienceRoom,  // D7a §4.15.7
	TypeQuestAccepted:       AudienceActor, // Q3a §9.3: private quest state
	TypeQuestStepAdvanced:   AudienceActor,
	TypeQuestCompleted:      AudienceActor,
	TypeQuestAbandoned:      AudienceActor,
}

// AudienceOf returns the audience fixed for type t by §2.4, and false
// if t is not in the closed set. Audience is never read off the event.
func AudienceOf(t string) (Audience, bool) {
	a, ok := audience[t]
	return a, ok
}
