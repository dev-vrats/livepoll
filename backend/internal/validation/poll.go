package validation

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

const (
	MinTitleLength  = 3
	MaxTitleLength  = 200
	MinOptions      = 2
	MaxOptions      = 10
	MinOptionLength = 1
	MaxOptionLength = 120
)

func ParseObjectID(raw string) (primitive.ObjectID, bool) {
	id, err := primitive.ObjectIDFromHex(strings.TrimSpace(raw))
	if err != nil {
		return primitive.NilObjectID, false
	}
	return id, true
}

func ValidateCreatePoll(title string, options []string, closesAt *time.Time, now time.Time) (string, []string, map[string]string) {
	fields := make(map[string]string)

	cleanTitle := strings.TrimSpace(title)
	titleLen := utf8.RuneCountInString(cleanTitle)
	if titleLen == 0 {
		fields["title"] = "Poll title is required."
	} else if titleLen < MinTitleLength || titleLen > MaxTitleLength {
		fields["title"] = fmt.Sprintf("Poll title must be between %d and %d characters.", MinTitleLength, MaxTitleLength)
	}

	cleanOptions := make([]string, 0, len(options))
	if len(options) < MinOptions || len(options) > MaxOptions {
		fields["options"] = fmt.Sprintf("Provide between %d and %d options.", MinOptions, MaxOptions)
	} else {
		seen := make(map[string]int, len(options))
		for i, raw := range options {
			text := strings.TrimSpace(raw)
			optLen := utf8.RuneCountInString(text)
			if optLen < MinOptionLength || optLen > MaxOptionLength {
				fields["options"] = fmt.Sprintf("Option %d must be between %d and %d characters.", i+1, MinOptionLength, MaxOptionLength)
				break
			}
			key := strings.ToLower(text)
			if firstIdx, dup := seen[key]; dup {
				fields["options"] = fmt.Sprintf("Option %d duplicates option %d.", i+1, firstIdx+1)
				break
			}
			seen[key] = i
			cleanOptions = append(cleanOptions, text)
		}
	}

	if closesAt != nil && !closesAt.After(now) {
		fields["closesAt"] = "Closing time must be in the future."
	}

	return cleanTitle, cleanOptions, fields
}
