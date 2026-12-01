package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/robinov/flare/internal/domain"
)

func (s *Store) CreateService(ctx context.Context, n *domain.ServiceNode) (*domain.ServiceNode, error) {
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO services (organization_id, name, tier, monitor_id)
		VALUES (?, ?, ?, ?)
	`, n.OrganizationID, n.Name, n.Tier, nullInt64(n.MonitorID))
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return s.GetService(ctx, id)
}

func (s *Store) GetService(ctx context.Context, id int64) (*domain.ServiceNode, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, organization_id, name, tier, monitor_id, created_at
		FROM services WHERE id = ?
	`, id)
	return scanService(row)
}

func (s *Store) ListServices(ctx context.Context, orgID int64) ([]domain.ServiceNode, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, organization_id, name, tier, monitor_id, created_at
		FROM services WHERE organization_id = ?
		ORDER BY
		  CASE tier WHEN 'edge' THEN 1 WHEN 'api' THEN 2 WHEN 'worker' THEN 3 WHEN 'data' THEN 4 ELSE 5 END,
		  name
	`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.ServiceNode
	for rows.Next() {
		n, err := scanServiceRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *n)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	deps, err := s.ListServiceDeps(ctx, orgID)
	if err != nil {
		return nil, err
	}
	depMap := map[int64][]int64{}
	revMap := map[int64][]int64{}
	for _, d := range deps {
		depMap[d.FromServiceID] = append(depMap[d.FromServiceID], d.ToServiceID)
		revMap[d.ToServiceID] = append(revMap[d.ToServiceID], d.FromServiceID)
	}

	for i := range out {
		out[i].DependsOn = depMap[out[i].ID]
		out[i].Dependents = revMap[out[i].ID]
		if out[i].MonitorID != nil {
			if m, err := s.GetMonitor(ctx, *out[i].MonitorID); err == nil {
				out[i].Monitor = m
			}
		}
	}
	return out, nil
}

func (s *Store) AddServiceDep(ctx context.Context, orgID, fromID, toID int64) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO service_deps (organization_id, from_service_id, to_service_id)
		VALUES (?, ?, ?)
	`, orgID, fromID, toID)
	return err
}

func (s *Store) ListServiceDeps(ctx context.Context, orgID int64) ([]domain.ServiceEdge, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, organization_id, from_service_id, to_service_id
		FROM service_deps WHERE organization_id = ?
	`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.ServiceEdge
	for rows.Next() {
		var e domain.ServiceEdge
		if err := rows.Scan(&e.ID, &e.OrganizationID, &e.FromServiceID, &e.ToServiceID); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) CreateSLO(ctx context.Context, slo *domain.SLO) (*domain.SLO, error) {
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO slos (organization_id, name, monitor_id, target_percent, window_days)
		VALUES (?, ?, ?, ?, ?)
	`, slo.OrganizationID, slo.Name, slo.MonitorID, slo.TargetPercent, slo.WindowDays)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return s.GetSLO(ctx, id)
}

func (s *Store) GetSLO(ctx context.Context, id int64) (*domain.SLO, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, organization_id, name, monitor_id, target_percent, window_days, created_at
		FROM slos WHERE id = ?
	`, id)
	return scanSLO(row)
}

func (s *Store) ListSLOs(ctx context.Context, orgID int64) ([]domain.SLO, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, organization_id, name, monitor_id, target_percent, window_days, created_at
		FROM slos WHERE organization_id = ?
		ORDER BY name
	`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.SLO
	for rows.Next() {
		slo, err := scanSLORow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *slo)
	}
	return out, rows.Err()
}

func (s *Store) CreateMaintenance(ctx context.Context, m *domain.MaintenanceWindow) (*domain.MaintenanceWindow, error) {
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO maintenance_windows (organization_id, title, starts_at, ends_at)
		VALUES (?, ?, ?, ?)
	`, m.OrganizationID, m.Title,
		m.StartsAt.UTC().Format(time.RFC3339Nano),
		m.EndsAt.UTC().Format(time.RFC3339Nano))
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return s.GetMaintenance(ctx, id)
}

func (s *Store) GetMaintenance(ctx context.Context, id int64) (*domain.MaintenanceWindow, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, organization_id, title, starts_at, ends_at, created_at
		FROM maintenance_windows WHERE id = ?
	`, id)
	var m domain.MaintenanceWindow
	var starts, ends, created any
	err := row.Scan(&m.ID, &m.OrganizationID, &m.Title, &starts, &ends, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	m.StartsAt, err = scanTime(starts)
	if err != nil {
		return nil, err
	}
	m.EndsAt, err = scanTime(ends)
	if err != nil {
		return nil, err
	}
	m.CreatedAt, err = scanTime(created)
	return &m, err
}

func (s *Store) ListMaintenance(ctx context.Context, orgID int64) ([]domain.MaintenanceWindow, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, organization_id, title, starts_at, ends_at, created_at
		FROM maintenance_windows WHERE organization_id = ?
		ORDER BY starts_at DESC LIMIT 50
	`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.MaintenanceWindow
	for rows.Next() {
		var m domain.MaintenanceWindow
		var starts, ends, created any
		if err := rows.Scan(&m.ID, &m.OrganizationID, &m.Title, &starts, &ends, &created); err != nil {
			return nil, err
		}
		m.StartsAt, err = scanTime(starts)
		if err != nil {
			return nil, err
		}
		m.EndsAt, err = scanTime(ends)
		if err != nil {
			return nil, err
		}
		m.CreatedAt, err = scanTime(created)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) CreateAlertChannel(ctx context.Context, c *domain.AlertChannel) (*domain.AlertChannel, error) {
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO alert_channels (organization_id, name, kind, target_url, enabled)
		VALUES (?, ?, ?, ?, ?)
	`, c.OrganizationID, c.Name, c.Kind, c.TargetURL, boolToInt(c.Enabled))
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return s.GetAlertChannel(ctx, id)
}

func (s *Store) GetAlertChannel(ctx context.Context, id int64) (*domain.AlertChannel, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, organization_id, name, kind, target_url, enabled, created_at
		FROM alert_channels WHERE id = ?
	`, id)
	return scanAlert(row)
}

func (s *Store) ListAlertChannels(ctx context.Context, orgID int64) ([]domain.AlertChannel, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, organization_id, name, kind, target_url, enabled, created_at
		FROM alert_channels WHERE organization_id = ?
		ORDER BY name
	`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.AlertChannel
	for rows.Next() {
		c, err := scanAlertRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *c)
	}
	return out, rows.Err()
}

func (s *Store) ListEnabledAlertChannels(ctx context.Context, orgID int64) ([]domain.AlertChannel, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, organization_id, name, kind, target_url, enabled, created_at
		FROM alert_channels WHERE organization_id = ? AND enabled = 1
	`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.AlertChannel
	for rows.Next() {
		c, err := scanAlertRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *c)
	}
	return out, rows.Err()
}

func (s *Store) CreateAPIKey(ctx context.Context, k *domain.APIKey) (*domain.APIKey, error) {
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO api_keys (organization_id, name, prefix, key_hash)
		VALUES (?, ?, ?, ?)
	`, k.OrganizationID, k.Name, k.Prefix, k.KeyHash)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return s.GetAPIKey(ctx, id)
}

func (s *Store) GetAPIKey(ctx context.Context, id int64) (*domain.APIKey, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, organization_id, name, prefix, key_hash, created_at, last_used_at
		FROM api_keys WHERE id = ?
	`, id)
	return scanAPIKey(row)
}

func (s *Store) GetAPIKeyByHash(ctx context.Context, hash string) (*domain.APIKey, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, organization_id, name, prefix, key_hash, created_at, last_used_at
		FROM api_keys WHERE key_hash = ?
	`, hash)
	return scanAPIKey(row)
}

func (s *Store) ListAPIKeys(ctx context.Context, orgID int64) ([]domain.APIKey, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, organization_id, name, prefix, key_hash, created_at, last_used_at
		FROM api_keys WHERE organization_id = ?
		ORDER BY created_at DESC
	`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.APIKey
	for rows.Next() {
		k, err := scanAPIKeyRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *k)
	}
	return out, rows.Err()
}

func (s *Store) TouchAPIKey(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE api_keys SET last_used_at = ? WHERE id = ?
	`, time.Now().UTC().Format(time.RFC3339Nano), id)
	return err
}

func (s *Store) AddAudit(ctx context.Context, e *domain.AuditEntry) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO audit_log (organization_id, actor, action, target, detail)
		VALUES (?, ?, ?, ?, ?)
	`, e.OrganizationID, e.Actor, e.Action, e.Target, e.Detail)
	return err
}

func (s *Store) ListAudit(ctx context.Context, orgID int64, limit int) ([]domain.AuditEntry, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, organization_id, actor, action, target, detail, created_at
		FROM audit_log WHERE organization_id = ?
		ORDER BY created_at DESC LIMIT ?
	`, orgID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.AuditEntry
	for rows.Next() {
		var e domain.AuditEntry
		var created any
		if err := rows.Scan(&e.ID, &e.OrganizationID, &e.Actor, &e.Action, &e.Target, &e.Detail, &created); err != nil {
			return nil, err
		}
		e.CreatedAt, err = scanTime(created)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func scanService(row *sql.Row) (*domain.ServiceNode, error) {
	var n domain.ServiceNode
	var mid sql.NullInt64
	var created any
	err := row.Scan(&n.ID, &n.OrganizationID, &n.Name, &n.Tier, &mid, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if mid.Valid {
		v := mid.Int64
		n.MonitorID = &v
	}
	n.CreatedAt, err = scanTime(created)
	return &n, err
}

func scanServiceRow(rows *sql.Rows) (*domain.ServiceNode, error) {
	var n domain.ServiceNode
	var mid sql.NullInt64
	var created any
	err := rows.Scan(&n.ID, &n.OrganizationID, &n.Name, &n.Tier, &mid, &created)
	if err != nil {
		return nil, err
	}
	if mid.Valid {
		v := mid.Int64
		n.MonitorID = &v
	}
	n.CreatedAt, err = scanTime(created)
	return &n, err
}

func scanSLO(row *sql.Row) (*domain.SLO, error) {
	var slo domain.SLO
	var created any
	err := row.Scan(&slo.ID, &slo.OrganizationID, &slo.Name, &slo.MonitorID, &slo.TargetPercent, &slo.WindowDays, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	slo.CreatedAt, err = scanTime(created)
	return &slo, err
}

func scanSLORow(rows *sql.Rows) (*domain.SLO, error) {
	var slo domain.SLO
	var created any
	err := rows.Scan(&slo.ID, &slo.OrganizationID, &slo.Name, &slo.MonitorID, &slo.TargetPercent, &slo.WindowDays, &created)
	if err != nil {
		return nil, err
	}
	slo.CreatedAt, err = scanTime(created)
	return &slo, err
}

func scanAlert(row *sql.Row) (*domain.AlertChannel, error) {
	var c domain.AlertChannel
	var enabled int
	var created any
	err := row.Scan(&c.ID, &c.OrganizationID, &c.Name, &c.Kind, &c.TargetURL, &enabled, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	c.Enabled = enabled == 1
	c.CreatedAt, err = scanTime(created)
	return &c, err
}

func scanAlertRow(rows *sql.Rows) (*domain.AlertChannel, error) {
	var c domain.AlertChannel
	var enabled int
	var created any
	err := rows.Scan(&c.ID, &c.OrganizationID, &c.Name, &c.Kind, &c.TargetURL, &enabled, &created)
	if err != nil {
		return nil, err
	}
	c.Enabled = enabled == 1
	c.CreatedAt, err = scanTime(created)
	return &c, err
}

func scanAPIKey(row *sql.Row) (*domain.APIKey, error) {
	var k domain.APIKey
	var created, last any
	err := row.Scan(&k.ID, &k.OrganizationID, &k.Name, &k.Prefix, &k.KeyHash, &created, &last)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	k.CreatedAt, err = scanTime(created)
	if err != nil {
		return nil, err
	}
	k.LastUsedAt, err = scanNullTime(last)
	return &k, err
}

func scanAPIKeyRow(rows *sql.Rows) (*domain.APIKey, error) {
	var k domain.APIKey
	var created, last any
	err := rows.Scan(&k.ID, &k.OrganizationID, &k.Name, &k.Prefix, &k.KeyHash, &created, &last)
	if err != nil {
		return nil, err
	}
	k.CreatedAt, err = scanTime(created)
	if err != nil {
		return nil, err
	}
	k.LastUsedAt, err = scanNullTime(last)
	return &k, err
}
