package validation

import (
	"net/mail"
	"strings"
	"unicode"
)

const (
	MaxEmailLength    = 254
	MinPasswordLength = 8
	MaxPasswordBytes  = 72 // bcrypt ignores bytes past 72
)

func NormalizeEmail(email string) string {
	return strings.TrimSpace(strings.ToLower(email))
}

func IsValidEmail(email string) bool {
	if email == "" || len(email) > MaxEmailLength {
		return false
	}
	if strings.ContainsAny(email, " \t\r\n") {
		return false
	}
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email {
		return false
	}
	parts := strings.Split(email, "@")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return false
	}
	domain := parts[1]
	return strings.Contains(domain, ".") && !strings.HasPrefix(domain, ".") && !strings.HasSuffix(domain, ".")
}

func ValidateSignup(email, password string) map[string]string {
	fields := make(map[string]string)

	normalized := NormalizeEmail(email)
	if normalized == "" {
		fields["email"] = "Email is required."
	} else if !IsValidEmail(normalized) {
		fields["email"] = "Enter a valid email address."
	}

	if password == "" {
		fields["password"] = "Password is required."
	} else if len([]rune(password)) < MinPasswordLength {
		fields["password"] = "Password must be at least 8 characters long."
	} else if len(password) > MaxPasswordBytes {
		fields["password"] = "Password must be 72 bytes or fewer."
	} else if !hasLetterAndDigit(password) {
		fields["password"] = "Password must contain at least one letter and one number."
	}

	return fields
}

func ValidateLogin(email, password string) map[string]string {
	fields := make(map[string]string)

	normalized := NormalizeEmail(email)
	if normalized == "" {
		fields["email"] = "Email is required."
	} else if !IsValidEmail(normalized) {
		fields["email"] = "Enter a valid email address."
	}

	if password == "" {
		fields["password"] = "Password is required."
	} else if len(password) > MaxPasswordBytes {
		fields["password"] = "Password must be 72 bytes or fewer."
	}

	return fields
}

func hasLetterAndDigit(s string) bool {
	var hasLetter, hasDigit bool
	for _, r := range s {
		if unicode.IsLetter(r) {
			hasLetter = true
		} else if unicode.IsDigit(r) {
			hasDigit = true
		}
		if hasLetter && hasDigit {
			return true
		}
	}
	return false
}
