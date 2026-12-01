package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/robinov/flare/internal/domain"
)

func (s *Store) CreateIncident(ctx context.Context, inc *domain.Incident, firstMessage string) (*domain.Incident, error) {
	err := s.WithTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `
			INSERT INTO incidents (organization_id, monitor_id, title, status, impact)
			VALUES (?, ?, ?, ?, ?)
		`, inc.OrganizationID, nullInt64(inc.MonitorID), inc.Title, string(inc.Status), string(inc.Impact))
		if err != nil {
			return err
		}
		id, _ := res.LastInsertId()
		inc.ID = id
		_, err = tx.ExecContext(ctx, `
			INSERT INTO incident_updates (incident_id, status, message)
			VALUES (?, ?, ?)
		`, id, string(inc.Status), firstMessage)
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.GetIncident(ctx, inc.ID)
}

func (s *Store) GetIncident(ctx context.Context, id int64) (*domain.Incident, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, organization_id, monitor_id, title, status, impact, created_at, resolved_at
		FROM incidents WHERE id = ?
	`, id)
	inc, err := scanIncident(row)
	if err != nil {
		return nil, err
	}
	updates, err := s.ListIncidentUpdates(ctx, id)
	if err != nil {
		return nil, err
	}
	inc.Updates = updates
	return inc, nil
}

func (s *Store) ListIncidents(ctx context.Context, orgID int64, openOnly bool) ([]domain.Incident, error) {
	q := `
		SELECT id, organization_id, monitor_id, title, status, impact, created_at, resolved_at
		FROM incidents WHERE organization_id = ?
	`
	args := []interface{}{orgID}
	if openOnly {
		q += ` AND status != 'resolved'`
	}
	q += ` ORDER BY created_at DESC LIMIT 50`

	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.Incident
	for rows.Next() {
		inc, err := scanIncidentRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *inc)
	}
	return out, rows.Err()
}

func (s *Store) AddIncidentUpdate(ctx context.Context, incidentID int64, status domain.IncidentStatus, message string) error {
	return s.WithTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO incident_updates (incident_id, status, message)
			VALUES (?, ?, ?)
		`, incidentID, string(status), message)
		if err != nil {
			return err
		}
		if status == domain.IncidentResolved {
			_, err = tx.ExecContext(ctx, `
				UPDATE incidents SET status = ?, resolved_at = ? WHERE id = ?
			`, string(status), time.Now().UTC().Format(time.RFC3339Nano), incidentID)
		} else {
			_, err = tx.ExecContext(ctx, `
				UPDATE incidents SET status = ?, resolved_at = NULL WHERE id = ?
			`, string(status), incidentID)
		}
		return err
	})
}

func (s *Store) ListIncidentUpdates(ctx context.Context, incidentID int64) ([]domain.IncidentUpdate, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, incident_id, status, message, created_at
		FROM incident_updates
		WHERE incident_id = ?
		ORDER BY created_at DESC
	`, incidentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.IncidentUpdate
	for rows.Next() {
		var u domain.IncidentUpdate
		var status string
		var created any
		if err := rows.Scan(&u.ID, &u.IncidentID, &status, &u.Message, &created); err != nil {
			return nil, err
		}
		u.Status = domain.IncidentStatus(status)
		u.CreatedAt, err = scanTime(created)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *Store) FindOpenIncidentForMonitor(ctx context.Context, orgID, monitorID int64) (*domain.Incident, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, organization_id, monitor_id, title, status, impact, created_at, resolved_at
		FROM incidents
		WHERE organization_id = ? AND monitor_id = ? AND status != 'resolved'
		ORDER BY created_at DESC
		LIMIT 1
	`, orgID, monitorID)
	return scanIncident(row)
}

func scanIncident(row *sql.Row) (*domain.Incident, error) {
	var inc domain.Incident
	var monitorID sql.NullInt64
	var status, impact string
	var created, resolved any
	err := row.Scan(&inc.ID, &inc.OrganizationID, &monitorID, &inc.Title, &status, &impact, &created, &resolved)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if monitorID.Valid {
		v := monitorID.Int64
		inc.MonitorID = &v
	}
	inc.Status = domain.IncidentStatus(status)
	inc.Impact = domain.IncidentImpact(impact)
	inc.CreatedAt, err = scanTime(created)
	if err != nil {
		return nil, err
	}
	inc.ResolvedAt, err = scanNullTime(resolved)
	return &inc, err
}

func scanIncidentRow(rows *sql.Rows) (*domain.Incident, error) {
	var inc domain.Incident
	var monitorID sql.NullInt64
	var status, impact string
	var created, resolved any
	err := rows.Scan(&inc.ID, &inc.OrganizationID, &monitorID, &inc.Title, &status, &impact, &created, &resolved)
	if err != nil {
		return nil, err
	}
	if monitorID.Valid {
		v := monitorID.Int64
		inc.MonitorID = &v
	}
	inc.Status = domain.IncidentStatus(status)
	inc.Impact = domain.IncidentImpact(impact)
	inc.CreatedAt, err = scanTime(created)
	if err != nil {
		return nil, err
	}
	inc.ResolvedAt, err = scanNullTime(resolved)
	return &inc, err
}
