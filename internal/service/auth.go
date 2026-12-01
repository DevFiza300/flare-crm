package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/robinov/flare/internal/domain"
	"github.com/robinov/flare/internal/store"
)

var (
	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrValidation         = errors.New("validation error")
	ErrForbidden          = errors.New("forbidden")
)

type AuthService struct {
	store *store.Store
}

func NewAuthService(s *store.Store) *AuthService {
	return &AuthService{store: s}
}

type RegisterInput struct {
	Name     string
	Email    string
	Password string
	OrgName  string
}

func (a *AuthService) Register(ctx context.Context, in RegisterInput) (*domain.User, *domain.Organization, string, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	in.OrgName = strings.TrimSpace(in.OrgName)

	if in.Name == "" || in.OrgName == "" {
		return nil, nil, "", fmt.Errorf("%w: name and organization are required", ErrValidation)
	}
	if _, err := mail.ParseAddress(in.Email); err != nil {
		return nil, nil, "", fmt.Errorf("%w: invalid email", ErrValidation)
	}
	if len(in.Password) < 8 {
		return nil, nil, "", fmt.Errorf("%w: password must be at least 8 characters", ErrValidation)
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, nil, "", err
	}

	user, err := a.store.CreateUser(ctx, in.Email, in.Name, string(hash))
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return nil, nil, "", fmt.Errorf("%w: email already registered", ErrValidation)
		}
		return nil, nil, "", err
	}

	slug := slugify(in.OrgName)
	org, err := a.store.CreateOrganization(ctx, in.OrgName, slug)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			slug = fmt.Sprintf("%s-%s", slug, randomSuffix(4))
			org, err = a.store.CreateOrganization(ctx, in.OrgName, slug)
		}
		if err != nil {
			return nil, nil, "", err
		}
	}

	if err := a.store.AddMembership(ctx, org.ID, user.ID, domain.RoleOwner); err != nil {
		return nil, nil, "", err
	}

	token, err := a.createSession(ctx, user.ID)
	if err != nil {
		return nil, nil, "", err
	}
	return user, org, token, nil
}

func (a *AuthService) Login(ctx context.Context, email, password string) (*domain.User, string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	user, err := a.store.GetUserByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, "", ErrInvalidCredentials
		}
		return nil, "", err
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		return nil, "", ErrInvalidCredentials
	}
	token, err := a.createSession(ctx, user.ID)
	if err != nil {
		return nil, "", err
	}
	return user, token, nil
}

func (a *AuthService) Logout(ctx context.Context, token string) error {
	return a.store.DeleteSession(ctx, token)
}

func (a *AuthService) UserFromSession(ctx context.Context, token string) (*domain.SessionUser, error) {
	if token == "" {
		return nil, store.ErrNotFound
	}
	return a.store.GetSessionUser(ctx, token)
}

func (a *AuthService) createSession(ctx context.Context, userID int64) (string, error) {
	token, err := randomToken(32)
	if err != nil {
		return "", err
	}
	expires := time.Now().Add(30 * 24 * time.Hour)
	if err := a.store.CreateSession(ctx, token, userID, expires); err != nil {
		return "", err
	}
	return token, nil
}

func randomToken(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func randomSuffix(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)[:n]
}

func slugify(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	lastDash := false
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			lastDash = false
		case r == ' ' || r == '-' || r == '_':
			if !lastDash && b.Len() > 0 {
				b.WriteByte('-')
				lastDash = true
			}
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "workspace"
	}
	return out
}
