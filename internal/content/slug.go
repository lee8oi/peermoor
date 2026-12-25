package content

// ValidSlug reports whether s satisfies the slug grammar of §1.3:
// [a-z][a-z0-9-]{0,31} — one lowercase letter, then 0 to 31 characters
// of lowercase letter, digit or hyphen; total length 1 to 32. ASCII
// only; any other byte (including UTF-8) fails.
func ValidSlug(s string) bool {
	if len(s) < 1 || len(s) > 32 {
		return false
	}
	if s[0] < 'a' || s[0] > 'z' {
		return false
	}
	for i := 1; i < len(s); i++ {
		c := s[i]
		ok := (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-'
		if !ok {
			return false
		}
	}
	return true
}
