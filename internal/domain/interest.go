package domain

import (
	"strings"
	"time"
	"unicode"
)

var portugueseStopWords = map[string]struct{}{
	"a": {}, "as": {}, "o": {}, "os": {}, "e": {}, "ou": {},
	"de": {}, "do": {}, "da": {}, "dos": {}, "das": {},
	"em": {}, "no": {}, "na": {}, "nos": {}, "nas": {},
	"por": {}, "para": {}, "pra": {}, "com": {}, "sem": {},
	"sob": {}, "sobre": {}, "ate": {}, "entre": {},
	"um": {}, "uma": {}, "uns": {}, "umas": {}, "ao": {}, "aos": {},
}

type UserInterest struct {
	ID             int64      `json:"id" db:"id"`
	UserID         int64      `json:"user_id" db:"user_id"`
	RawTerm        string     `json:"raw_term" db:"raw_term"`
	PositiveTokens []string   `json:"positive_tokens" db:"positive_tokens"`
	NegativeTokens []string   `json:"negative_tokens" db:"negative_tokens"`
	MaxPrice       *float64   `json:"max_price,omitempty" db:"max_price"`
	Active         bool       `json:"active" db:"active"`
	CreatedAt      time.Time  `json:"created_at" db:"created_at"`
	LastAlertAt    *time.Time `json:"last_alert_at,omitempty" db:"last_alert_at"`
}

func NewUserInterest(userID int64, rawTerm string, maxPrice *float64) (*UserInterest, error) {
	return NewUserInterestWithExclusions(userID, rawTerm, "", maxPrice)
}

func NewUserInterestWithExclusions(userID int64, rawTerm string, excludedTerms string, maxPrice *float64) (*UserInterest, error) {
	if userID <= 0 {
		return nil, ErrUnauthorized
	}
	if maxPrice != nil && *maxPrice <= 0 {
		return nil, ErrInvalidPrice
	}

	cleanRaw := strings.TrimSpace(rawTerm)
	if cleanRaw == "" {
		return nil, ErrEmptyInterestTerm
	}

	words := strings.Fields(cleanRaw)
	posSet := make(map[string]struct{}, len(words))
	negSet := make(map[string]struct{}, len(words))

	cleanPositiveParts := make([]string, 0, len(words))
	positiveTokens := make([]string, 0, len(words))
	negativeTokens := make([]string, 0, len(words))

	appendNegative := func(input string) {
		stripped := strings.TrimLeft(input, "-")
		if stripped == "" {
			return
		}
		for _, tok := range Tokenize(stripped) {
			if _, exists := negSet[tok]; !exists {
				negSet[tok] = struct{}{}
				negativeTokens = append(negativeTokens, tok)
			}
		}
	}

	for _, word := range words {
		if strings.HasPrefix(word, "-") {
			appendNegative(word)
			continue
		}

		cleanPositiveParts = append(cleanPositiveParts, word)
		for _, tok := range Tokenize(word) {
			if _, isStopWord := portugueseStopWords[tok]; isStopWord {
				continue
			}
			if _, exists := posSet[tok]; !exists {
				posSet[tok] = struct{}{}
				positiveTokens = append(positiveTokens, tok)
			}
		}
	}

	if cleanExcl := strings.TrimSpace(excludedTerms); cleanExcl != "" {
		parts := strings.FieldsFunc(cleanExcl, func(r rune) bool {
			return unicode.IsSpace(r) || r == ',' || r == ';'
		})
		for _, part := range parts {
			appendNegative(part)
		}
	}

	if len(positiveTokens) == 0 {
		return nil, ErrEmptyInterestTerm
	}

	return &UserInterest{
		UserID:         userID,
		RawTerm:        strings.Join(cleanPositiveParts, " "),
		PositiveTokens: positiveTokens,
		NegativeTokens: negativeTokens,
		MaxPrice:       maxPrice,
		Active:         true,
		CreatedAt:      time.Now().UTC(),
	}, nil
}
