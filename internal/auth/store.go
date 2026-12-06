package auth

import (
	"context"
	"errors"
	"time"

	"github.com/dev-sandip/GoQ/internal/auth/authdb"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Store translates generated PostgreSQL rows into the auth package's types.
type Store struct {
	queries *authdb.Queries
}

func NewStore(conn authdb.DBTX) *Store {
	return &Store{queries: authdb.New(conn)}
}

func (s *Store) CheckSchema(ctx context.Context) error {
	return s.queries.CheckSchema(ctx)
}

func (s *Store) createUser(ctx context.Context, profile User, hash []byte) (User, error) {
	row, err := s.queries.CreateUser(ctx, authdb.CreateUserParams{
		ID: profile.ID, Name: profile.Name, Email: profile.Email,
		Role: string(profile.Role), PasswordHash: hash,
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "auth_users_email_key" {
		return User{}, ErrEmailTaken
	}
	return profileFromRow(authdb.UserByIDRow(row)), err
}

func (s *Store) credentials(ctx context.Context, email string) (User, []byte, error) {
	row, err := s.queries.CredentialsByEmail(ctx, email)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, nil, ErrInvalidCredentials
	}
	return User{row.ID, row.Name, row.Email, Role(row.Role), row.CreatedAt.Time.UTC()}, row.PasswordHash, err
}

func (s *Store) createSession(ctx context.Context, id uuid.UUID, tokenHash []byte) (time.Time, error) {
	expiry, err := s.queries.CreateSession(ctx, authdb.CreateSessionParams{UserID: id, TokenHash: tokenHash})
	return expiry.Time.UTC(), err
}

func (s *Store) userBySession(ctx context.Context, tokenHash []byte) (User, error) {
	row, err := s.queries.UserBySession(ctx, tokenHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrUnauthenticated
	}
	return profileFromRow(authdb.UserByIDRow(row)), err
}

func (s *Store) deleteSession(ctx context.Context, tokenHash []byte) error {
	return s.queries.DeleteSession(ctx, tokenHash)
}

func (s *Store) userByID(ctx context.Context, id uuid.UUID) (User, error) {
	row, err := s.queries.UserByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrUserNotFound
	}
	return profileFromRow(row), err
}

func profileFromRow(row authdb.UserByIDRow) User {
	return User{ID: row.ID, Name: row.Name, Email: row.Email, Role: Role(row.Role), CreatedAt: row.CreatedAt.Time.UTC()}
}
