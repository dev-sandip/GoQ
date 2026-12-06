package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/mail"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

type Role string

const (
	RoleUser  Role = "user"
	RoleAdmin Role = "admin"

	sessionTokenSize = 32
	maxPasswordBytes = 1024
)

var (
	ErrInvalidUser        = errors.New("name and email must be valid, and password must have at least 15 characters and at most 1024 bytes")
	ErrEmailTaken         = errors.New("email is already registered")
	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrUnauthenticated    = errors.New("a valid bearer token is required")
	ErrForbidden          = errors.New("admin role required")
	ErrUserNotFound       = errors.New("user not found")
	ErrInvalidID          = errors.New("invalid user ID")
)

// User is the public account profile. Credentials live in the store.
type User struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Email     string    `json:"email"`
	Role      Role      `json:"role"`
	CreatedAt time.Time `json:"created_at"`
}

type NewUser struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

type Credentials struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type Session struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
	User      User      `json:"user"`
}

// Service owns registration, login, session validation and role decisions.
type Service struct {
	store     *Store
	hashSlots chan struct{}
	tracer    trace.Tracer
}

func NewService(store *Store, tracer trace.Tracer) *Service {
	return &Service{store: store, hashSlots: make(chan struct{}, 4), tracer: tracer}
}

func (s *Service) Register(ctx context.Context, input NewUser) (_ User, err error) {
	ctx, span := s.tracer.Start(ctx, "auth.register")
	defer func() { finishAuthSpan(span, err) }()

	return s.createUser(ctx, input, RoleUser)
}

// CreateAdmin is used by the local operator command.
func (s *Service) CreateAdmin(ctx context.Context, input NewUser) (User, error) {
	return s.createUser(ctx, input, RoleAdmin)
}

func (s *Service) createUser(ctx context.Context, input NewUser, role Role) (User, error) {
	name := strings.TrimSpace(input.Name)
	email, validEmail := normalizeEmail(input.Email)
	if !validEmail || name == "" || utf8.RuneCountInString(name) > 120 ||
		strings.IndexFunc(name, unicode.IsControl) >= 0 ||
		utf8.RuneCountInString(input.Password) < 15 || len(input.Password) > maxPasswordBytes {
		return User{}, ErrInvalidUser
	}
	hash, err := s.hashPassword(ctx, input.Password)
	if err != nil {
		return User{}, err
	}
	return s.store.createUser(ctx, User{ID: uuid.New(), Name: name, Email: email, Role: role}, hash)
}

func (s *Service) Login(ctx context.Context, input Credentials) (_ Session, err error) {
	ctx, span := s.tracer.Start(ctx, "auth.login")
	defer func() { finishAuthSpan(span, err) }()

	email, validEmail := normalizeEmail(input.Email)
	if !validEmail || input.Password == "" || len(input.Password) > maxPasswordBytes {
		return Session{}, ErrInvalidCredentials
	}
	user, hash, err := s.store.credentials(ctx, email)
	if err != nil && !errors.Is(err, ErrInvalidCredentials) {
		return Session{}, err
	}
	valid, verifyErr := s.verifyPassword(ctx, input.Password, hash)
	if verifyErr != nil {
		return Session{}, verifyErr
	}
	if !valid || err != nil {
		return Session{}, ErrInvalidCredentials
	}

	var random [sessionTokenSize]byte
	if _, err := rand.Read(random[:]); err != nil {
		return Session{}, err
	}
	token := base64.RawURLEncoding.EncodeToString(random[:])
	digest := sha256.Sum256(random[:])
	expires, err := s.store.createSession(ctx, user.ID, digest[:])
	if err != nil {
		return Session{}, err
	}
	return Session{Token: token, ExpiresAt: expires, User: user}, nil
}

func (s *Service) Authenticate(ctx context.Context, token string) (_ User, err error) {
	ctx, span := s.tracer.Start(ctx, "auth.authenticate")
	defer func() { finishAuthSpan(span, err) }()

	digest, err := tokenDigest(token)
	if err != nil {
		return User{}, err
	}
	return s.store.userBySession(ctx, digest[:])
}

func (s *Service) Logout(ctx context.Context, token string) (err error) {
	ctx, span := s.tracer.Start(ctx, "auth.logout")
	defer func() { finishAuthSpan(span, err) }()

	digest, err := tokenDigest(token)
	if err != nil {
		return err
	}
	return s.store.deleteSession(ctx, digest[:])
}

func (s *Service) AdminUser(ctx context.Context, actor User, id uuid.UUID) (_ User, err error) {
	ctx, span := s.tracer.Start(ctx, "auth.admin_user")
	defer func() { finishAuthSpan(span, err) }()

	if actor.Role != RoleAdmin {
		return User{}, ErrForbidden
	}
	return s.store.userByID(ctx, id)
}

func finishAuthSpan(span trace.Span, err error) {
	defer span.End()
	switch {
	case err == nil:
		span.SetAttributes(attribute.String("goq.auth.outcome", "success"))
	case errors.Is(err, ErrInvalidUser), errors.Is(err, ErrEmailTaken),
		errors.Is(err, ErrInvalidCredentials), errors.Is(err, ErrUnauthenticated),
		errors.Is(err, ErrForbidden), errors.Is(err, ErrUserNotFound):
		span.SetAttributes(attribute.String("goq.auth.outcome", "rejected"))
	default:
		// Database errors may include sensitive values.
		span.SetAttributes(attribute.String("goq.auth.outcome", "error"))
		span.SetStatus(codes.Error, "auth operation failed")
	}
}

func normalizeEmail(raw string) (string, bool) {
	email := strings.TrimSpace(raw)
	if email == "" || len(email) > 254 {
		return "", false
	}
	parsed, err := mail.ParseAddress(email)
	if err != nil || parsed.Address != email {
		return "", false
	}
	return strings.ToLower(email), true
}

func tokenDigest(token string) ([sha256.Size]byte, error) {
	if len(token) != base64.RawURLEncoding.EncodedLen(sessionTokenSize) {
		return [sha256.Size]byte{}, ErrUnauthenticated
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(token)
	if err != nil {
		return [sha256.Size]byte{}, ErrUnauthenticated
	}
	return sha256.Sum256(raw), nil
}
