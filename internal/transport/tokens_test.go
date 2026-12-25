package transport

import (
	"testing"
	"time"

	"github.com/lee8oi/peermoor/internal/store"
)

func TestMemoryTokensExpiryAndSliding(t *testing.T) {
	m := newMemoryTokens()

	// A token issued with a past ttl is already expired (§6.3).
	m.Issue("dead", "alice", "gate", -time.Second)
	if _, ok := m.Lookup("dead", tokenTTL); ok {
		t.Error("expired token must not attach")
	}

	// A fresh token attaches, and Lookup slides its expiry.
	m.Issue("live", "alice", "gate", time.Hour)
	got, ok := m.Lookup("live", tokenTTL)
	if !ok {
		t.Fatal("fresh token must attach")
	}
	if got.Account != "alice" || got.Room != "gate" {
		t.Errorf("entry = %+v, want alice/gate", got)
	}
	if got.Expiry.Before(time.Now().Add(tokenTTL - time.Minute)) {
		t.Errorf("expiry not slid forward: %v", got.Expiry)
	}
	if got.Expiry.IsZero() {
		t.Error("TokenEntry.Expiry must be populated (§4.4)")
	}

	// One live token per account: a fresh login replaces the old.
	m.Issue("next", "alice", "gate", time.Hour)
	if _, ok := m.Lookup("live", tokenTTL); ok {
		t.Error("replaced token must be gone")
	}
}

// fakeTokenStore is an in-memory TokenStore for the persistence test.
type fakeTokenStore struct {
	byAccount map[string][]store.TokenEntry
}

func (f *fakeTokenStore) Tokens(account string) []store.TokenEntry {
	return append([]store.TokenEntry{}, f.byAccount[account]...)
}

func (f *fakeTokenStore) SetTokens(account string, toks []store.TokenEntry) error {
	if f.byAccount == nil {
		f.byAccount = map[string][]store.TokenEntry{}
	}
	f.byAccount[account] = append([]store.TokenEntry{}, toks...)
	return nil
}

func (f *fakeTokenStore) TokenByHash(hash string) (string, store.TokenEntry, bool) {
	for acc, toks := range f.byAccount {
		for _, tk := range toks {
			if tk.Hash == hash {
				return acc, tk, true
			}
		}
	}
	return "", store.TokenEntry{}, false
}

func TestStoreTokensPersistAcrossRestart(t *testing.T) {
	persist := &fakeTokenStore{}
	st := newStoreTokens(persist)

	st.Issue("raw-token", "alice", "gate", time.Hour)
	got, ok := st.Lookup("raw-token", tokenTTL)
	if !ok {
		t.Fatal("issued token must attach")
	}
	if got.Account != "alice" || got.Expiry.IsZero() {
		t.Errorf("entry = %+v", got)
	}
	// The raw token never reaches the store (§4.2).
	for _, toks := range persist.byAccount {
		for _, tk := range toks {
			if tk.Hash == "raw-token" || len(tk.Hash) != 64 {
				t.Errorf("stored hash = %q, want a 64-hex digest", tk.Hash)
			}
		}
	}

	// Restart: a fresh Tokens over the same store still resolves it.
	again := newStoreTokens(persist)
	if _, ok := again.Lookup("raw-token", tokenTTL); !ok {
		t.Fatal("token must survive a restart (persisted for accounts, §4.4)")
	}

	// Expiry is enforced from the stored entry, not memory.
	st.Issue("expired", "bob", "exchange", -time.Second)
	if _, ok := again.Lookup("expired", tokenTTL); ok {
		t.Error("expired persisted token must not attach")
	}
	if _, _, ok := persist.TokenByHash(hashToken("expired")); ok {
		t.Error("expired token must be dropped from the store")
	}

	// Attached stays runtime-only (§4.4): a new impl starts free.
	again.SetAttached("raw-token", true)
	fresh := newStoreTokens(persist)
	entry, ok := fresh.Lookup("raw-token", tokenTTL)
	if !ok {
		t.Fatal("token must attach after restart")
	}
	if entry.Attached {
		t.Error("Attached must not persist across instances (§4.4)")
	}
}

// TestServerTokenWiring: Server.tokens() picks the persisted impl
// when TokenStore is wired, memory otherwise.
func TestServerTokenWiring(t *testing.T) {
	s := New(newStubStore(), nil)
	if _, ok := s.tokens().(*memoryTokens); !ok {
		t.Errorf("default tokens = %T, want *memoryTokens", s.tokens())
	}

	s2 := New(newStubStore(), nil)
	s2.TokenPersist = &fakeTokenStore{}
	if _, ok := s2.tokens().(*storeTokens); !ok {
		t.Errorf("wired tokens = %T, want *storeTokens", s2.tokens())
	}
}
