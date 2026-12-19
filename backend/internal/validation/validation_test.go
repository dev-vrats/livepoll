package validation

import (
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

func TestValidateSignup(t *testing.T) {
	tests := []struct {
		name       string
		email      string
		password   string
		wantFields []string
	}{
		{name: "valid", email: "alice@example.com", password: "Password1", wantFields: nil},
		{name: "bad email format", email: "alice@localhost", password: "Password1", wantFields: []string{"email"}},
		{name: "display name rejected", email: "Alice <alice@example.com>", password: "Password1", wantFields: []string{"email"}},
		{name: "short password", email: "alice@example.com", password: "Ab1", wantFields: []string{"password"}},
		{name: "no digit password", email: "alice@example.com", password: "PasswordOnly", wantFields: []string{"password"}},
		{name: "over 72 bytes password", email: "alice@example.com", password: strings.Repeat("a", 72) + "1", wantFields: []string{"password"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ValidateSignup(tc.email, tc.password)
			if len(got) != len(tc.wantFields) {
				t.Fatalf("got errors %v, want fields %v", got, tc.wantFields)
			}
			for _, field := range tc.wantFields {
				if got[field] == "" {
					t.Errorf("expected error for field %q, got %v", field, got)
				}
			}
		})
	}
}

func TestValidateCreatePoll(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	future := now.Add(time.Hour)
	past := now.Add(-time.Minute)

	t.Run("valid trimmed poll", func(t *testing.T) {
		title, opts, fields := ValidateCreatePoll("  Best day?  ", []string{" Mon ", "Tue"}, &future, now)
		if len(fields) != 0 {
			t.Fatalf("unexpected errors: %v", fields)
		}
		if title != "Best day?" {
			t.Fatalf("got title %q", title)
		}
		if opts[0] != "Mon" || opts[1] != "Tue" {
			t.Fatalf("got options %v", opts)
		}
	})

	t.Run("short title", func(t *testing.T) {
		_, _, fields := ValidateCreatePoll("Hi", []string{"A", "B"}, nil, now)
		if fields["title"] == "" {
			t.Fatalf("expected title error, got %v", fields)
		}
	})

	t.Run("too few options", func(t *testing.T) {
		_, _, fields := ValidateCreatePoll("Valid title", []string{"Only one"}, nil, now)
		if fields["options"] == "" {
			t.Fatalf("expected options error, got %v", fields)
		}
	})

	t.Run("too many options", func(t *testing.T) {
		opts := []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11"}
		_, _, fields := ValidateCreatePoll("Valid title", opts, nil, now)
		if fields["options"] == "" {
			t.Fatalf("expected options error, got %v", fields)
		}
	})

	t.Run("blank option", func(t *testing.T) {
		_, _, fields := ValidateCreatePoll("Valid title", []string{"One", "   "}, nil, now)
		if fields["options"] == "" {
			t.Fatalf("expected options error, got %v", fields)
		}
	})

	t.Run("duplicate options case insensitive", func(t *testing.T) {
		_, _, fields := ValidateCreatePoll("Valid title", []string{"Go", "go"}, nil, now)
		if fields["options"] == "" {
			t.Fatalf("expected duplicate options error, got %v", fields)
		}
	})

	t.Run("option too long", func(t *testing.T) {
		_, _, fields := ValidateCreatePoll("Valid title", []string{"A", strings.Repeat("x", MaxOptionLength+1)}, nil, now)
		if fields["options"] == "" {
			t.Fatalf("expected option length error, got %v", fields)
		}
	})

	t.Run("closesAt in past", func(t *testing.T) {
		_, _, fields := ValidateCreatePoll("Valid title", []string{"A", "B"}, &past, now)
		if fields["closesAt"] == "" {
			t.Fatalf("expected closesAt error, got %v", fields)
		}
	})
}

func TestParseObjectID(t *testing.T) {
	valid := primitive.NewObjectID().Hex()
	if id, ok := ParseObjectID(valid); !ok || id.Hex() != valid {
		t.Fatalf("expected valid ObjectID %s to parse", valid)
	}
	if _, ok := ParseObjectID("not-an-object-id"); ok {
		t.Fatal("expected invalid ObjectID to fail")
	}
}
