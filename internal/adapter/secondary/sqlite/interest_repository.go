package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/matrocheetos/telegram-monitor/internal/domain"
	"github.com/matrocheetos/telegram-monitor/internal/port"
)

type InterestRepository struct {
	db *sql.DB
}

var _ port.InterestRepository = (*InterestRepository)(nil)

func NewInterestRepository(db *sql.DB) *InterestRepository {
	return &InterestRepository{db: db}
}

type interestRow struct {
	ID             int64
	UserID         int64
	Term           string
	PositiveTokens string
	NegativeTokens string
	MaxPrice       *float64
	Active         bool
	CreatedAt      time.Time
	LastAlertAt    any
}

func parseNullableTimestamp(raw any) (*time.Time, error) {
	if raw == nil {
		return nil, nil
	}

	switch v := raw.(type) {
	case time.Time:
		if v.IsZero() {
			return nil, nil
		}
		utc := v.UTC()
		return &utc, nil
	case []byte:
		return parseTimestampString(string(v))
	case string:
		return parseTimestampString(v)
	case int64:
		utc := time.Unix(v, 0).UTC()
		return &utc, nil
	default:
		return nil, fmt.Errorf("unsupported timestamp type %T", raw)
	}
}

func parseTimestampString(raw string) (*time.Time, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, nil
	}

	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02 15:04:05.999999999-07:00",
		"2006-01-02 15:04:05.999999999Z07:00",
		"2006-01-02 15:04:05.999999999",
		"2006-01-02 15:04:05-07:00",
		"2006-01-02 15:04:05Z07:00",
		"2006-01-02 15:04:05",
	}

	for _, layout := range layouts {
		if parsed, err := time.Parse(layout, s); err == nil {
			utc := parsed.UTC()
			return &utc, nil
		}
	}

	return nil, fmt.Errorf("parse timestamp %q", s)
}

func (r *interestRow) toDomain() (*domain.UserInterest, error) {
	var posTokens []string
	if err := json.Unmarshal([]byte(r.PositiveTokens), &posTokens); err != nil {
		return nil, fmt.Errorf("unmarshal positive tokens: %w", err)
	}

	var negTokens []string
	if err := json.Unmarshal([]byte(r.NegativeTokens), &negTokens); err != nil {
		return nil, fmt.Errorf("unmarshal negative tokens: %w", err)
	}

	lastAlertAt, err := parseNullableTimestamp(r.LastAlertAt)
	if err != nil {
		return nil, fmt.Errorf("parse last_alert_at: %w", err)
	}

	return &domain.UserInterest{
		ID:             r.ID,
		UserID:         r.UserID,
		RawTerm:        r.Term,
		PositiveTokens: posTokens,
		NegativeTokens: negTokens,
		MaxPrice:       r.MaxPrice,
		Active:         r.Active,
		CreatedAt:      r.CreatedAt,
		LastAlertAt:    lastAlertAt,
	}, nil
}

func (r *InterestRepository) CreateInterest(ctx context.Context, interest *domain.UserInterest) error {
	posJSON, err := json.Marshal(interest.PositiveTokens)
	if err != nil {
		return fmt.Errorf("sqlite: marshal positive tokens: %w", err)
	}

	negJSON, err := json.Marshal(interest.NegativeTokens)
	if err != nil {
		return fmt.Errorf("sqlite: marshal negative tokens: %w", err)
	}

	query := `
		INSERT INTO user_interests (user_id, term, positive_tokens, negative_tokens, max_price, active, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`
	interest.CreatedAt = time.Now().UTC()
	res, err := r.db.ExecContext(ctx, query,
		interest.UserID,
		interest.RawTerm,
		string(posJSON),
		string(negJSON),
		interest.MaxPrice,
		interest.Active,
		interest.CreatedAt,
	)
	if err != nil {
		return fmt.Errorf("sqlite: create interest failed: %w", err)
	}

	id, err := res.LastInsertId()
	if err != nil {
		return fmt.Errorf("sqlite: failed to get last insert id: %w", err)
	}
	interest.ID = id

	return nil
}

func (r *InterestRepository) UpdateInterest(ctx context.Context, interest *domain.UserInterest) error {
	posJSON, err := json.Marshal(interest.PositiveTokens)
	if err != nil {
		return fmt.Errorf("sqlite: marshal positive tokens: %w", err)
	}

	negJSON, err := json.Marshal(interest.NegativeTokens)
	if err != nil {
		return fmt.Errorf("sqlite: marshal negative tokens: %w", err)
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("sqlite: begin update interest tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	updateQuery := `
		UPDATE user_interests
		SET term = ?, positive_tokens = ?, negative_tokens = ?, max_price = ?
		WHERE id = ? AND user_id = ?
	`
	res, err := tx.ExecContext(ctx, updateQuery,
		interest.RawTerm,
		string(posJSON),
		string(negJSON),
		interest.MaxPrice,
		interest.ID,
		interest.UserID,
	)
	if err != nil {
		return fmt.Errorf("sqlite: update interest failed: %w", err)
	}

	rowsAffected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("sqlite: check update rows affected failed: %w", err)
	}
	if rowsAffected == 0 {
		return domain.ErrNotFound
	}

	selectQuery := `
		SELECT
			ui.active,
			ui.created_at,
			(
				SELECT MAX(mp.created_at)
				FROM matched_products mp
				WHERE mp.interest_id = ui.id AND mp.user_id = ui.user_id
			) AS last_alert_at
		FROM user_interests ui
		WHERE ui.id = ? AND ui.user_id = ?
	`
	var lastAlertRaw any
	if err := tx.QueryRowContext(ctx, selectQuery, interest.ID, interest.UserID).Scan(
		&interest.Active,
		&interest.CreatedAt,
		&lastAlertRaw,
	); err != nil {
		return fmt.Errorf("sqlite: reload updated interest failed: %w", err)
	}

	lastAlertAt, err := parseNullableTimestamp(lastAlertRaw)
	if err != nil {
		return fmt.Errorf("sqlite: parse updated interest last_alert_at: %w", err)
	}
	interest.LastAlertAt = lastAlertAt

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("sqlite: commit update interest tx: %w", err)
	}

	return nil
}

func (r *InterestRepository) ListInterestsByUserID(ctx context.Context, userID int64) ([]*domain.UserInterest, error) {
	query := `
		SELECT
			ui.id,
			ui.user_id,
			ui.term,
			ui.positive_tokens,
			ui.negative_tokens,
			ui.max_price,
			ui.active,
			ui.created_at,
			(
				SELECT MAX(mp.created_at)
				FROM matched_products mp
				WHERE mp.interest_id = ui.id AND mp.user_id = ui.user_id
			) AS last_alert_at
		FROM user_interests ui
		WHERE ui.user_id = ?
		ORDER BY ui.id DESC
	`
	rows, err := r.db.QueryContext(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("sqlite: list interests by user failed: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var interests []*domain.UserInterest
	for rows.Next() {
		var row interestRow
		if err := rows.Scan(
			&row.ID,
			&row.UserID,
			&row.Term,
			&row.PositiveTokens,
			&row.NegativeTokens,
			&row.MaxPrice,
			&row.Active,
			&row.CreatedAt,
			&row.LastAlertAt,
		); err != nil {
			return nil, fmt.Errorf("sqlite: scan interest row failed: %w", err)
		}
		item, err := row.toDomain()
		if err != nil {
			return nil, fmt.Errorf("sqlite: parse interest row: %w", err)
		}
		interests = append(interests, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("sqlite: iterate interest rows failed: %w", err)
	}

	return interests, nil
}

func (r *InterestRepository) ListAllActiveInterests(ctx context.Context) ([]*domain.UserInterest, error) {
	query := `
		SELECT id, user_id, term, positive_tokens, negative_tokens, max_price, active, created_at
		FROM user_interests
		WHERE active = 1
		ORDER BY id ASC
	`
	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("sqlite: list active interests failed: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var interests []*domain.UserInterest
	for rows.Next() {
		var row interestRow
		if err := rows.Scan(
			&row.ID,
			&row.UserID,
			&row.Term,
			&row.PositiveTokens,
			&row.NegativeTokens,
			&row.MaxPrice,
			&row.Active,
			&row.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("sqlite: scan interest row failed: %w", err)
		}
		item, err := row.toDomain()
		if err != nil {
			return nil, fmt.Errorf("sqlite: parse interest row: %w", err)
		}
		interests = append(interests, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("sqlite: iterate interest rows failed: %w", err)
	}

	return interests, nil
}

func (r *InterestRepository) CountActiveInterestsByUser(ctx context.Context) (map[int64]int, error) {
	query := `
		SELECT user_id, COUNT(*)
		FROM user_interests
		WHERE active = 1
		GROUP BY user_id
	`
	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("sqlite: count active interests by user failed: %w", err)
	}
	defer func() { _ = rows.Close() }()

	counts := make(map[int64]int)
	for rows.Next() {
		var userID int64
		var count int
		if err := rows.Scan(&userID, &count); err != nil {
			return nil, fmt.Errorf("sqlite: scan active interest count failed: %w", err)
		}
		counts[userID] = count
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("sqlite: iterate active interest count rows failed: %w", err)
	}

	return counts, nil
}

func (r *InterestRepository) DeleteInterest(ctx context.Context, userID, id int64) error {
	query := "DELETE FROM user_interests WHERE id = ? AND user_id = ?"
	res, err := r.db.ExecContext(ctx, query, id, userID)
	if err != nil {
		return fmt.Errorf("sqlite: delete interest failed: %w", err)
	}

	rows, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("sqlite: check rows affected failed: %w", err)
	}
	if rows == 0 {
		return domain.ErrNotFound
	}
	return nil
}
