package store

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
)

// ReservedAccount is the guest keyword: it can never be an account
// name (§4.9.6).
const ReservedAccount = "guest"

// CanonicaliseAccount lower-cases name and checks the §4.9.6 grammar
// [a-z0-9][a-z0-9-]{1,23} — 2 to 24 characters, no leading hyphen.
// "guest" is reserved. Returns the canonical form (login is
// case-insensitive: callers canonicalise before lookup).
func CanonicaliseAccount(name string) (string, error) {
	canonical := strings.ToLower(name)
	if len(canonical) < 2 || len(canonical) > 24 {
		return "", errors.New("account name must be 2 to 24 characters")
	}
	if canonical == ReservedAccount {
		return "", fmt.Errorf("%q is reserved", ReservedAccount)
	}
	for i := 0; i < len(canonical); i++ {
		c := canonical[i]
		switch {
		case c >= 'a' && c <= 'z', c >= '0' && c <= '9':
			continue
		case c == '-' && i > 0:
			continue
		default:
			return "", errors.New("account name may contain only letters, digits and hyphens, starting with a letter or digit")
		}
	}
	return canonical, nil
}

// ValidatePassword enforces the §4.9.6 password rules: non-empty, at
// least 8 characters, at most 72 bytes (bcrypt's limit — the cap
// amended to ≤ 72 bytes by §4.13; the old ≤ 256 sentence is struck).
func ValidatePassword(password string) error {
	if utf8.RuneCountInString(password) < 8 {
		return errors.New("password must be at least 8 characters")
	}
	if len(password) > 72 {
		return errors.New("password must be at most 72 bytes")
	}
	return nil
}

// Exists reports whether the account name is taken. Names are
// canonicalised first (case-insensitive); a name that cannot be an
// account simply does not exist.
func (s *Store) Exists(name string) (bool, error) {
	st := s.state
	if st == nil {
		return false, errors.New("store: no state loaded")
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	canonical, err := CanonicaliseAccount(name)
	if err != nil {
		return false, nil
	}
	_, ok := st.Accounts[canonical]
	return ok, nil
}

// Authenticate verifies a password against the stored bcrypt hash.
// The name is canonicalised (case-insensitive login, §4.9.6); an
// unknown or malformed name is a non-match, not an error. A password
// that fails the §4.9.6 rules can never match a hash this store
// created, so it is a non-match too.
func (s *Store) Authenticate(name, password string) (bool, error) {
	st := s.state
	if st == nil {
		return false, errors.New("store: no state loaded")
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	canonical, err := CanonicaliseAccount(name)
	if err != nil {
		return false, nil
	}
	acc := st.Accounts[canonical]
	if acc == nil {
		return false, nil
	}
	if ValidatePassword(password) != nil {
		return false, nil
	}
	if err := bcryptCompare(acc.Hash, password); err != nil {
		if errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
			return false, nil
		}
		return false, fmt.Errorf("store: verify password: %w", err)
	}
	return true, nil
}

// Create registers a new account under the canonical name with a
// bcrypt hash of the password (§4.9.6 grammar and password rules are
// enforced here; duplicates and the reserved name are refused). The
// hash is computed outside the state lock — bcrypt is deliberately
// slow — and the lock only guards the duplicate check and the insert.
func (s *Store) Create(name, password string) error {
	st := s.state
	if st == nil {
		return errors.New("store: no state loaded")
	}
	canonical, err := CanonicaliseAccount(name)
	if err != nil {
		return err
	}
	if err := ValidatePassword(password); err != nil {
		return err
	}
	hash, err := bcryptHash(password)
	if err != nil {
		// bcrypt refuses passwords over 72 bytes; surface it as a
		// store error rather than a silent truncation.
		return fmt.Errorf("store: hash password: %w", err)
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	if _, exists := st.Accounts[canonical]; exists {
		return fmt.Errorf("account %q already exists", canonical)
	}
	st.Accounts[canonical] = &Account{Hash: hash}
	st.dirty = true
	return nil
}

// --- resume tokens (§4.2, §4.4) -------------------------------------------

// Tokens returns a copy of the account's persisted resume tokens
// (hash + expiry — the raw token is never stored). The account is
// canonicalised; an unknown account yields nil.
func (s *Store) Tokens(account string) []TokenEntry {
	st := s.state
	if st == nil {
		return nil
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	canonical, err := CanonicaliseAccount(account)
	if err != nil {
		return nil
	}
	acc := st.Accounts[canonical]
	if acc == nil || len(acc.Tokens) == 0 {
		return nil
	}
	return append([]TokenEntry{}, acc.Tokens...)
}

// SetTokens replaces the account's resume-token set and marks the
// store dirty: the file write happens on the engine's next Save —
// never on the caller's goroutine (§4.5). The account is
// canonicalised; an unknown account is an error.
func (s *Store) SetTokens(account string, toks []TokenEntry) error {
	st := s.state
	if st == nil {
		return errors.New("store: no state loaded")
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	canonical, err := CanonicaliseAccount(account)
	if err != nil {
		return err
	}
	acc := st.Accounts[canonical]
	if acc == nil {
		return fmt.Errorf("store: unknown account %q", canonical)
	}
	acc.Tokens = append([]TokenEntry{}, toks...)
	st.dirty = true
	return nil
}

// TokenByHash resolves a persisted token hash to its account and
// entry. Callers hash the opaque token themselves — the store only
// ever sees the digest (§4.2).
func (s *Store) TokenByHash(hash string) (account string, entry TokenEntry, ok bool) {
	st := s.state
	if st == nil || hash == "" {
		return "", TokenEntry{}, false
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	for name, acc := range st.Accounts {
		if acc == nil {
			continue
		}
		for _, t := range acc.Tokens {
			if t.Hash == hash {
				return name, t, true
			}
		}
	}
	return "", TokenEntry{}, false
}
