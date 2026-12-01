package handlers

import (
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/robinov/flare/internal/domain"
	"github.com/robinov/flare/internal/http/middleware"
)

type Renderer struct {
	tmpl    *template.Template
	appName string
}

func NewRenderer(templateFS fs.FS, appName string) (*Renderer, error) {
	funcs := template.FuncMap{
		"upper": strings.ToUpper,
		"lower": strings.ToLower,
		"title": func(s string) string {
			if s == "" {
				return s
			}
			return strings.ToUpper(s[:1]) + s[1:]
		},
		"formatTime": func(t time.Time) string {
			if t.IsZero() {
				return "—"
			}
			return t.Local().Format("Jan 2, 15:04")
		},
		"formatTimePtr": func(t *time.Time) string {
			if t == nil {
				return "Never"
			}
			return t.Local().Format("Jan 2, 15:04")
		},
		"relTime": func(t time.Time) string {
			d := time.Since(t)
			switch {
			case d < time.Minute:
				return "just now"
			case d < time.Hour:
				return fmt.Sprintf("%dm ago", int(d.Minutes()))
			case d < 24*time.Hour:
				return fmt.Sprintf("%dh ago", int(d.Hours()))
			default:
				return fmt.Sprintf("%dd ago", int(d.Hours()/24))
			}
		},
		"relTimePtr": func(t *time.Time) string {
			if t == nil {
				return "never"
			}
			d := time.Since(*t)
			switch {
			case d < time.Minute:
				return "just now"
			case d < time.Hour:
				return fmt.Sprintf("%dm ago", int(d.Minutes()))
			case d < 24*time.Hour:
				return fmt.Sprintf("%dh ago", int(d.Hours()))
			default:
				return fmt.Sprintf("%dd ago", int(d.Hours()/24))
			}
		},
		"statusClass": func(s domain.MonitorStatus) string {
			switch s {
			case domain.MonitorStatusUp:
				return "ok"
			case domain.MonitorStatusDown:
				return "down"
			case domain.MonitorStatusPaused:
				return "paused"
			default:
				return "pending"
			}
		},
		"incidentClass": func(s domain.IncidentStatus) string {
			switch s {
			case domain.IncidentResolved:
				return "ok"
			case domain.IncidentMonitoring:
				return "pending"
			default:
				return "down"
			}
		},
		"impactClass": func(i domain.IncidentImpact) string {
			switch i {
			case domain.ImpactCritical, domain.ImpactMajor:
				return "down"
			case domain.ImpactMinor:
				return "pending"
			default:
				return "ok"
			}
		},
		"pct": func(v float64) string {
			return fmt.Sprintf("%.3f%%", v)
		},
		"latency": func(ms *int64) string {
			if ms == nil {
				return "—"
			}
			return fmt.Sprintf("%dms", *ms)
		},
		"dict": func(values ...interface{}) map[string]interface{} {
			m := make(map[string]interface{}, len(values)/2)
			for i := 0; i+1 < len(values); i += 2 {
				k, _ := values[i].(string)
				m[k] = values[i+1]
			}
			return m
		},
		"safeURL": func(s string) template.URL {
			return template.URL(s)
		},
	}

	root := template.New("root").Funcs(funcs)
	err := fs.WalkDir(templateFS, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".html") {
			return nil
		}
		b, err := fs.ReadFile(templateFS, path)
		if err != nil {
			return err
		}
		name := filepath.ToSlash(path)
		_, err = root.New(name).Parse(string(b))
		return err
	})
	if err != nil {
		return nil, err
	}
	return &Renderer{tmpl: root, appName: appName}, nil
}

type PageData struct {
	AppName string
	Title   string
	User    *domain.SessionUser
	Org     *domain.Organization
	Orgs    []domain.Organization
	Flash   string
	Error   string
	Data    interface{}
}

func (r *Renderer) Render(w http.ResponseWriter, req *http.Request, name string, data PageData) {
	data.AppName = r.appName
	if data.User == nil {
		data.User = middleware.UserFrom(req.Context())
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := r.tmpl.ExecuteTemplate(w, name, data); err != nil {
		http.Error(w, "template error: "+err.Error(), http.StatusInternalServerError)
	}
}
