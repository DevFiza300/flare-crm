package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/robinov/flare/internal/domain"
)

func (s *Store) CreateMonitor(ctx context.Context, m *domain.Monitor) (*domain.Monitor, error) {
	if m.Kind == "" {
		m.Kind = domain.MonitorKindHTTP
	}
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO monitors (
			organization_id, name, kind, url, method, expected_status,
			interval_sec, timeout_sec, grace_sec, heartbeat_token, status
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, m.OrganizationID, m.Name, string(m.Kind), m.URL, m.Method, m.ExpectedStatus,
		m.IntervalSec, m.TimeoutSec, m.GraceSec, m.HeartbeatToken, string(m.Status))
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return s.GetMonitor(ctx, id)
}

func (s *Store) GetMonitor(ctx context.Context, id int64) (*domain.Monitor, error) {
	row := s.db.QueryRowContext(ctx, monitorSelect+` WHERE id = ?`, id)
	return scanMonitor(row)
}

func (s *Store) GetMonitorByHeartbeatToken(ctx context.Context, token string) (*domain.Monitor, error) {
	row := s.db.QueryRowContext(ctx, monitorSelect+` WHERE heartbeat_token = ? AND kind = 'heartbeat'`, token)
	return scanMonitor(row)
}

func (s *Store) ListMonitors(ctx context.Context, orgID int64) ([]domain.Monitor, error) {
	rows, err := s.db.QueryContext(ctx, monitorSelect+` WHERE organization_id = ? ORDER BY name`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanMonitors(rows)
}

func (s *Store) ListDueMonitors(ctx context.Context, now time.Time) ([]domain.Monitor, error) {
	rows, err := s.db.QueryContext(ctx, monitorSelect+`
		WHERE status != 'paused'
		ORDER BY CASE WHEN last_checked_at IS NULL THEN 0 ELSE 1 END, last_checked_at ASC
		LIMIT 100
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	all, err := scanMonitors(rows)
	if err != nil {
		return nil, err
	}

	var due []domain.Monitor
	for _, m := range all {
		switch m.Kind {
		case domain.MonitorKindHeartbeat:
			grace := m.GraceSec
			if grace <= 0 {
				grace = m.IntervalSec
			}
			if m.LastCheckedAt == nil {
				// Give new heartbeats one grace window before alerting.
				if time.Since(m.CreatedAt) > time.Duration(grace)*time.Second {
					due = append(due, m)
				}
				continue
			}
			if time.Since(*m.LastCheckedAt) > time.Duration(grace)*time.Second {
				due = append(due, m)
			}
		default:
			if m.LastCheckedAt == nil {
				due = append(due, m)
				continue
			}
			next := m.LastCheckedAt.Add(time.Duration(m.IntervalSec) * time.Second)
			if !next.After(now) {
				due = append(due, m)
			}
		}
		if len(due) >= 50 {
			break
		}
	}
	return due, nil
}

func (s *Store) UpdateMonitorStatus(ctx context.Context, id int64, status domain.MonitorStatus, latencyMs int64, checkedAt time.Time) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE monitors
		SET status = ?, last_checked_at = ?, last_latency_ms = ?
		WHERE id = ?
	`, string(status), checkedAt.UTC().Format(time.RFC3339Nano), latencyMs, id)
	return err
}

func (s *Store) TouchHeartbeat(ctx context.Context, id int64, at time.Time) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE monitors
		SET status = 'up', last_checked_at = ?, last_latency_ms = 0
		WHERE id = ?
	`, at.UTC().Format(time.RFC3339Nano), id)
	return err
}

func (s *Store) InsertCheckResult(ctx context.Context, r *domain.CheckResult) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO check_results (monitor_id, success, status_code, latency_ms, error, checked_at)
		VALUES (?, ?, ?, ?, ?, ?)
	`, r.MonitorID, boolToInt(r.Success), r.StatusCode, r.LatencyMs, r.Error,
		r.CheckedAt.UTC().Format(time.RFC3339Nano))
	return err
}

func (s *Store) ListRecentChecks(ctx context.Context, monitorID int64, limit int) ([]domain.CheckResult, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, monitor_id, success, status_code, latency_ms, error, checked_at
		FROM check_results
		WHERE monitor_id = ?
		ORDER BY checked_at DESC
		LIMIT ?
	`, monitorID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.CheckResult
	for rows.Next() {
		var r domain.CheckResult
		var success int
		var checked any
		if err := rows.Scan(&r.ID, &r.MonitorID, &success, &r.StatusCode, &r.LatencyMs, &r.Error, &checked); err != nil {
			return nil, err
		}
		r.Success = success == 1
		r.CheckedAt, err = scanTime(checked)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) DeleteMonitor(ctx context.Context, orgID, id int64) error {
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM monitors WHERE id = ? AND organization_id = ?`, id, orgID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) SetMonitorPaused(ctx context.Context, orgID, id int64, paused bool) error {
	status := domain.MonitorStatusPending
	if paused {
		status = domain.MonitorStatusPaused
	}
	res, err := s.db.ExecContext(ctx,
		`UPDATE monitors SET status = ? WHERE id = ? AND organization_id = ?`,
		string(status), id, orgID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) DashboardStats(ctx context.Context, orgID int64) (*domain.DashboardStats, error) {
	stats := &domain.DashboardStats{}

	err := s.db.QueryRowContext(ctx, `
		SELECT
			COUNT(*),
			SUM(CASE WHEN status = 'up' THEN 1 ELSE 0 END),
			SUM(CASE WHEN status = 'down' THEN 1 ELSE 0 END),
			SUM(CASE WHEN kind = 'heartbeat' THEN 1 ELSE 0 END)
		FROM monitors WHERE organization_id = ?
	`, orgID).Scan(&stats.MonitorCount, &stats.UpCount, &stats.DownCount, &stats.HeartbeatCount)
	if err != nil {
		return nil, err
	}

	err = s.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM incidents
		WHERE organization_id = ? AND status != 'resolved'
	`, orgID).Scan(&stats.OpenIncidents)
	if err != nil {
		return nil, err
	}

	err = s.db.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM check_results cr
		JOIN monitors m ON m.id = cr.monitor_id
		WHERE m.organization_id = ?
		  AND datetime(cr.checked_at) >= datetime('now', '-1 day')
	`, orgID).Scan(&stats.ChecksLast24h)
	if err != nil {
		return nil, err
	}

	var success, total sql.NullFloat64
	err = s.db.QueryRowContext(ctx, `
		SELECT
			SUM(CASE WHEN cr.success = 1 THEN 1.0 ELSE 0.0 END),
			COUNT(*)
		FROM check_results cr
		JOIN monitors m ON m.id = cr.monitor_id
		WHERE m.organization_id = ?
		  AND datetime(cr.checked_at) >= datetime('now', '-30 day')
	`, orgID).Scan(&success, &total)
	if err != nil {
		return nil, err
	}
	if total.Valid && total.Float64 > 0 {
		stats.AvgUptime30d = (success.Float64 / total.Float64) * 100
	} else {
		stats.AvgUptime30d = 100
	}

	err = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM services WHERE organization_id = ?`, orgID).Scan(&stats.ServicesCount)
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC().Format(time.RFC3339Nano)
	err = s.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM maintenance_windows
		WHERE organization_id = ? AND starts_at <= ? AND ends_at >= ?
	`, orgID, now, now).Scan(&stats.ActiveMaintenance)
	if err != nil {
		return nil, err
	}

	return stats, nil
}

func (s *Store) UptimePercent(ctx context.Context, monitorID int64, days int) (float64, error) {
	var success, total sql.NullFloat64
	err := s.db.QueryRowContext(ctx, `
		SELECT
			SUM(CASE WHEN success = 1 THEN 1.0 ELSE 0.0 END),
			COUNT(*)
		FROM check_results
		WHERE monitor_id = ?
		  AND datetime(checked_at) >= datetime('now', ?)
	`, monitorID, fmt.Sprintf("-%d day", days)).Scan(&success, &total)
	if err != nil {
		return 100, err
	}
	if !total.Valid || total.Float64 == 0 {
		return 100, nil
	}
	return (success.Float64 / total.Float64) * 100, nil
}

func (s *Store) IsInMaintenance(ctx context.Context, orgID int64, at time.Time) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM maintenance_windows
		WHERE organization_id = ? AND starts_at <= ? AND ends_at >= ?
	`, orgID, at.UTC().Format(time.RFC3339Nano), at.UTC().Format(time.RFC3339Nano)).Scan(&n)
	return n > 0, err
}

const monitorSelect = `
		SELECT id, organization_id, name, kind, url, method, expected_status,
		       interval_sec, timeout_sec, grace_sec, heartbeat_token, status,
		       last_checked_at, last_latency_ms, created_at
		FROM monitors`

func scanMonitor(row *sql.Row) (*domain.Monitor, error) {
	var m domain.Monitor
	var kind, status string
	var lastChecked, created any
	var latency sql.NullInt64
	err := row.Scan(
		&m.ID, &m.OrganizationID, &m.Name, &kind, &m.URL, &m.Method, &m.ExpectedStatus,
		&m.IntervalSec, &m.TimeoutSec, &m.GraceSec, &m.HeartbeatToken, &status,
		&lastChecked, &latency, &created,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	m.Kind = domain.MonitorKind(kind)
	m.Status = domain.MonitorStatus(status)
	m.LastCheckedAt, err = scanNullTime(lastChecked)
	if err != nil {
		return nil, err
	}
	if latency.Valid {
		v := latency.Int64
		m.LastLatencyMs = &v
	}
	m.CreatedAt, err = scanTime(created)
	return &m, err
}

func scanMonitors(rows *sql.Rows) ([]domain.Monitor, error) {
	var out []domain.Monitor
	for rows.Next() {
		var m domain.Monitor
		var kind, status string
		var lastChecked, created any
		var latency sql.NullInt64
		if err := rows.Scan(
			&m.ID, &m.OrganizationID, &m.Name, &kind, &m.URL, &m.Method, &m.ExpectedStatus,
			&m.IntervalSec, &m.TimeoutSec, &m.GraceSec, &m.HeartbeatToken, &status,
			&lastChecked, &latency, &created,
		); err != nil {
			return nil, err
		}
		m.Kind = domain.MonitorKind(kind)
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
		out = append(out, m)
	}
	return out, rows.Err()
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
