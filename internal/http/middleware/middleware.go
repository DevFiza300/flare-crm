package middleware

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/robinov/flare/internal/domain"
	"github.com/robinov/flare/internal/service"
)

type ctxKey string

const (
	UserKey      ctxKey = "user"
	SessionKey   ctxKey = "session"
	RequestIDKey ctxKey = "request_id"
)

func UserFrom(ctx context.Context) *domain.SessionUser {
	u, _ := ctx.Value(UserKey).(*domain.SessionUser)
	return u
}

func SessionFrom(ctx context.Context) string {
	t, _ := ctx.Value(SessionKey).(string)
	return t
}

type Middleware func(http.Handler) http.Handler

func RequestLogger(log *slog.Logger) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			ww := &statusWriter{ResponseWriter: w, status: 200}
			next.ServeHTTP(ww, r)
			log.Info("request",
				"method", r.Method,
				"path", r.URL.Path,
				"status", ww.status,
				"duration", time.Since(start),
				"ip", r.RemoteAddr,
			)
		})
	}
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func SecureHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		w.Header().Set("X-XSS-Protection", "0")
		next.ServeHTTP(w, r)
	})
}

func LoadSession(auth *service.AuthService, cookieName string) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c, err := r.Cookie(cookieName)
			if err == nil && c.Value != "" {
				user, err := auth.UserFromSession(r.Context(), c.Value)
				if err == nil {
					ctx := context.WithValue(r.Context(), UserKey, user)
					ctx = context.WithValue(ctx, SessionKey, c.Value)
					r = r.WithContext(ctx)
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

func RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if UserFrom(r.Context()) == nil {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func Chain(h http.Handler, mws ...Middleware) http.Handler {
	for i := len(mws) - 1; i >= 0; i-- {
		h = mws[i](h)
	}
	return h
}
