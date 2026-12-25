package store

import (
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

func TestCanonicaliseAccount(t *testing.T) {
	valid := []struct {
		in   string
		want string
	}{
		{"alice", "alice"},
		{"Alice", "alice"}, // case-insensitive login (§4.9.6)
		{"BOB-2", "bob-2"},
		{"a1", "a1"},   // minimum length 2
		{"0a", "0a"},   // digit may lead
		{"ab-", "ab-"}, // trailing hyphen allowed
		{"a" + strings.Repeat("b", 23), "a" + strings.Repeat("b", 23)}, // 24 = max
	}
	for _, tc := range valid {
		got, err := CanonicaliseAccount(tc.in)
		if err != nil {
			t.Errorf("CanonicaliseAccount(%q): unexpected error %v", tc.in, err)
			continue
		}
		if got != tc.want {
			t.Errorf("CanonicaliseAccount(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}

	invalid := []string{
		"",
		"a",                           // too short
		"a" + strings.Repeat("b", 24), // 25 = too long
		"-bob",                        // leading hyphen
		"guest",                       // reserved
		"Guest",                       // reserved after canonicalisation
		"GUEST",
		"bob!", // bad character
		"bob_",
		"bob bob",
		"bób", // non-ascii
	}
	for _, in := range invalid {
		if got, err := CanonicaliseAccount(in); err == nil {
			t.Errorf("CanonicaliseAccount(%q) = %q, want error", in, got)
		}
	}
}

func TestValidatePassword(t *testing.T) {
	valid := []string{
		"12345678",              // minimum 8 characters
		"correct horse battery", // words fine
		strings.Repeat("a", 72), // maximum 72 bytes (§4.13 cap)
		"密码密码密码密码",              // 8 characters (runes), 24 bytes
		strings.Repeat("é", 36), // 36 characters, exactly 72 bytes
	}
	for _, pw := range valid {
		if err := ValidatePassword(pw); err != nil {
			t.Errorf("ValidatePassword(%.16q): unexpected error %v", pw, err)
		}
	}

	invalid := []string{
		"",                      // empty
		"1234567",               // 7 characters
		"short",                 // 5
		strings.Repeat("a", 73), // 73 bytes — over the §4.13 cap
		strings.Repeat("é", 37), // 37 characters but 74 bytes: the cap is bytes, not runes
	}
	for _, pw := range invalid {
		if err := ValidatePassword(pw); err == nil {
			t.Errorf("ValidatePassword(%.16q): want error", pw)
		}
	}
}

// The cap is enforced on the Create path too: an over-long password
// never reaches bcrypt (§4.13 amends §4.9.6 to ≤ 72 bytes).
func TestCreateRefusesOverCapPassword(t *testing.T) {
	s := New(t.TempDir())
	mustLoad(t, s)

	err := s.Create("bob", strings.Repeat("a", 73))
	if err == nil {
		t.Fatal("Create with a 73-byte password: want error, got nil")
	}
	if s.State().Accounts["bob"] != nil {
		t.Error("over-cap password must not create an account")
	}
}

func TestCreateAndAuthenticate(t *testing.T) {
	s := New(t.TempDir())
	mustLoad(t, s)

	if err := s.Create("Alice", "hunter22"); err != nil {
		t.Fatalf("Create: %v", err)
	}

	// Stored under the canonical name with a bcrypt hash.
	acc := s.State().Accounts["alice"]
	if acc == nil {
		t.Fatal("account not stored under canonical name")
	}
	if !strings.HasPrefix(acc.Hash, "$2") {
		t.Errorf("hash = %q, want bcrypt ($2...)", acc.Hash)
	}
	if acc.Hash == "hunter22" {
		t.Error("password stored in clear")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(acc.Hash), []byte("hunter22")); err != nil {
		t.Errorf("stored hash does not verify: %v", err)
	}

	// Exists and Authenticate are case-insensitive.
	for _, name := range []string{"alice", "Alice", "ALICE"} {
		ok, err := s.Exists(name)
		if err != nil || !ok {
			t.Errorf("Exists(%q) = %v, %v; want true, nil", name, ok, err)
		}
		ok, err = s.Authenticate(name, "hunter22")
		if err != nil || !ok {
			t.Errorf("Authenticate(%q) = %v, %v; want true, nil", name, ok, err)
		}
	}

	// Wrong password, unknown name, malformed name: no match, no error.
	for _, tc := range []struct{ name, pw string }{
		{"alice", "wrong-pass"},
		{"nobody", "hunter22"},
		{"x", "hunter22"}, // invalid grammar cannot exist
		{"guest", "hunter22"},
		{"alice", "short"}, // invalid password can never match
	} {
		ok, err := s.Authenticate(tc.name, tc.pw)
		if err != nil {
			t.Errorf("Authenticate(%q, %q): unexpected error %v", tc.name, tc.pw, err)
		}
		if ok {
			t.Errorf("Authenticate(%q, %q) = true, want false", tc.name, tc.pw)
		}
	}
}

func TestCreateRules(t *testing.T) {
	s := New(t.TempDir())
	mustLoad(t, s)

	if err := s.Create("alice", "hunter22"); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if err := s.Create("ALICE", "another-pass"); err == nil {
		t.Error("duplicate (case-insensitive): want error")
	}
	if err := s.Create("guest", "hunter22"); err == nil {
		t.Error("reserved name: want error")
	}
	if err := s.Create("bob", "short"); err == nil {
		t.Error("short password: want error")
	}
	if err := s.Create("-bad", "hunter22"); err == nil {
		t.Error("bad grammar: want error")
	}

	// Create marks the store dirty so the account persists.
	if !s.state.dirty {
		t.Error("Create must mark the store dirty")
	}
}

func TestAccountOpsRequireLoadedState(t *testing.T) {
	s := New(t.TempDir()) // no Load
	if err := s.Create("alice", "hunter22"); err == nil {
		t.Error("Create before Load: want error")
	}
	if _, err := s.Exists("alice"); err == nil {
		t.Error("Exists before Load: want error")
	}
	if _, err := s.Authenticate("alice", "hunter22"); err == nil {
		t.Error("Authenticate before Load: want error")
	}
}
