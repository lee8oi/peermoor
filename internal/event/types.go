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
	TypeShopTransaction = "shop.transaction"
)

// allTypes is the canonical ordered list of the 20 §2.4 names.
var allTypes = []string{
	TypeSessionConnected,
	TypeSessionDisconnected,
	TypeRoomEntered,
	TypeRoomLeft,
	TypeChatSpoken,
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
	TypeShopTransaction,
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
	TypeShopTransaction:     AudienceRoom,
}

// AudienceOf returns the audience fixed for type t by §2.4, and false
// if t is not in the closed set. Audience is never read off the event.
func AudienceOf(t string) (Audience, bool) {
	a, ok := audience[t]
	return a, ok
}
