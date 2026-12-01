package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/robinov/flare/internal/domain"
)

var ErrNotFound = errors.New("not found")

func (s *Store) CreateUser(ctx context.Context, email, name, passwordHash string) (*domain.User, error) {
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO users (email, name, password_hash) VALUES (?, ?, ?)`,
		email, name, passwordHash,
	)
	if err != nil {
		return nil, fmt.Errorf("create user: %w", err)
	}
	id, _ := res.LastInsertId()
	return s.GetUserByID(ctx, id)
}

func (s *Store) GetUserByID(ctx context.Context, id int64) (*domain.User, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id, email, name, password_hash, created_at FROM users WHERE id = ?`, id)
	return scanUser(row)
}

func (s *Store) GetUserByEmail(ctx context.Context, email string) (*domain.User, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id, email, name, password_hash, created_at FROM users WHERE email = ?`, email)
	return scanUser(row)
}

func scanUser(row *sql.Row) (*domain.User, error) {
	var u domain.User
	var created any
	err := row.Scan(&u.ID, &u.Email, &u.Name, &u.PasswordHash, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	u.CreatedAt, err = scanTime(created)
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (s *Store) CreateSession(ctx context.Context, token string, userID int64, expiresAt time.Time) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO sessions (token, user_id, expires_at) VALUES (?, ?, ?)`,
		token, userID, expiresAt.UTC().Format(time.RFC3339Nano),
	)
	return err
}

func (s *Store) GetSessionUser(ctx context.Context, token string) (*domain.SessionUser, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT u.id, u.email, u.name
		FROM sessions s
		JOIN users u ON u.id = s.user_id
		WHERE s.token = ? AND s.expires_at > ?
	`, token, time.Now().UTC().Format(time.RFC3339Nano))

	var su domain.SessionUser
	err := row.Scan(&su.UserID, &su.Email, &su.Name)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &su, err
}

func (s *Store) DeleteSession(ctx context.Context, token string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE token = ?`, token)
	return err
}

func (s *Store) CreateOrganization(ctx context.Context, name, slug string) (*domain.Organization, error) {
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO organizations (name, slug) VALUES (?, ?)`, name, slug)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return s.GetOrganizationByID(ctx, id)
}

func (s *Store) GetOrganizationByID(ctx context.Context, id int64) (*domain.Organization, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id, name, slug, created_at FROM organizations WHERE id = ?`, id)
	return scanOrg(row)
}

func (s *Store) GetOrganizationBySlug(ctx context.Context, slug string) (*domain.Organization, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id, name, slug, created_at FROM organizations WHERE slug = ?`, slug)
	return scanOrg(row)
}

func scanOrg(row *sql.Row) (*domain.Organization, error) {
	var o domain.Organization
	var created any
	err := row.Scan(&o.ID, &o.Name, &o.Slug, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	o.CreatedAt, err = scanTime(created)
	return &o, err
}

func (s *Store) AddMembership(ctx context.Context, orgID, userID int64, role domain.MembershipRole) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO memberships (organization_id, user_id, role) VALUES (?, ?, ?)`,
		orgID, userID, string(role),
	)
	return err
}

func (s *Store) ListOrganizationsForUser(ctx context.Context, userID int64) ([]domain.Organization, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT o.id, o.name, o.slug, o.created_at
		FROM organizations o
		JOIN memberships m ON m.organization_id = o.id
		WHERE m.user_id = ?
		ORDER BY o.name
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.Organization
	for rows.Next() {
		var o domain.Organization
		var created any
		if err := rows.Scan(&o.ID, &o.Name, &o.Slug, &created); err != nil {
			return nil, err
		}
		o.CreatedAt, err = scanTime(created)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

func (s *Store) UserBelongsToOrg(ctx context.Context, userID, orgID int64) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM memberships WHERE user_id = ? AND organization_id = ?`,
		userID, orgID,
	).Scan(&n)
	return n > 0, err
}
