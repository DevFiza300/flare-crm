package store

import (
	"context"
	"database/sql"
	"errors"

	"github.com/robinov/flare/internal/domain"
)

func (s *Store) CreateStatusPage(ctx context.Context, sp *domain.StatusPage) (*domain.StatusPage, error) {
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO status_pages (organization_id, name, slug, headline, is_public)
		VALUES (?, ?, ?, ?, ?)
	`, sp.OrganizationID, sp.Name, sp.Slug, sp.Headline, boolToInt(sp.IsPublic))
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return s.GetStatusPage(ctx, id)
}

func (s *Store) GetStatusPage(ctx context.Context, id int64) (*domain.StatusPage, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, organization_id, name, slug, headline, is_public, created_at
		FROM status_pages WHERE id = ?
	`, id)
	return scanStatusPage(row)
}

func (s *Store) GetStatusPageBySlug(ctx context.Context, slug string) (*domain.StatusPage, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, organization_id, name, slug, headline, is_public, created_at
		FROM status_pages WHERE slug = ?
	`, slug)
	return scanStatusPage(row)
}

func (s *Store) ListStatusPages(ctx context.Context, orgID int64) ([]domain.StatusPage, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, organization_id, name, slug, headline, is_public, created_at
		FROM status_pages WHERE organization_id = ?
		ORDER BY name
	`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.StatusPage
	for rows.Next() {
		sp, err := scanStatusPageRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *sp)
	}
	return out, rows.Err()
}

func (s *Store) AddStatusPageComponent(ctx context.Context, c *domain.StatusPageComponent) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO status_page_components (status_page_id, monitor_id, display_name, sort_order)
		VALUES (?, ?, ?, ?)
	`, c.StatusPageID, c.MonitorID, c.DisplayName, c.SortOrder)
	return err
}

func (s *Store) ListStatusPageComponents(ctx context.Context, pageID int64) ([]domain.StatusPageComponent, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT c.id, c.status_page_id, c.monitor_id, c.display_name, c.sort_order,
		       m.id, m.organization_id, m.name, m.url, m.method, m.expected_status,
		       m.interval_sec, m.timeout_sec, m.status, m.last_checked_at, m.last_latency_ms, m.created_at
		FROM status_page_components c
		JOIN monitors m ON m.id = c.monitor_id
		WHERE c.status_page_id = ?
		ORDER BY c.sort_order, c.id
	`, pageID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.StatusPageComponent
	for rows.Next() {
		var c domain.StatusPageComponent
		var m domain.Monitor
		var status string
		var lastChecked, created any
		var latency sql.NullInt64
		if err := rows.Scan(
			&c.ID, &c.StatusPageID, &c.MonitorID, &c.DisplayName, &c.SortOrder,
			&m.ID, &m.OrganizationID, &m.Name, &m.URL, &m.Method, &m.ExpectedStatus,
			&m.IntervalSec, &m.TimeoutSec, &status, &lastChecked, &latency, &created,
		); err != nil {
			return nil, err
		}
		m.Status = domain.MonitorStatus(status)
		var err error
		m.LastCheckedAt, err = scanNullTime(lastChecked)
		if err != nil {
			return nil, err
		}
		if latency.Valid {
			v := latency.Int64
			m.LastLatencyMs = &v
		}
		m.CreatedAt, err = scanTime(created)
		if err != nil {
			return nil, err
		}
		c.Monitor = &m
		out = append(out, c)
	}
	return out, rows.Err()
}

func scanStatusPage(row *sql.Row) (*domain.StatusPage, error) {
	var sp domain.StatusPage
	var public int
	var created any
	err := row.Scan(&sp.ID, &sp.OrganizationID, &sp.Name, &sp.Slug, &sp.Headline, &public, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	sp.IsPublic = public == 1
	sp.CreatedAt, err = scanTime(created)
	return &sp, err
}

func scanStatusPageRow(rows *sql.Rows) (*domain.StatusPage, error) {
	var sp domain.StatusPage
	var public int
	var created any
	err := rows.Scan(&sp.ID, &sp.OrganizationID, &sp.Name, &sp.Slug, &sp.Headline, &public, &created)
	if err != nil {
		return nil, err
	}
	sp.IsPublic = public == 1
	sp.CreatedAt, err = scanTime(created)
	return &sp, err
}
