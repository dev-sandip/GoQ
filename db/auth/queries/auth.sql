-- name: CreateUser :one
INSERT INTO auth_users (id, name, email, password_hash, role)
VALUES ($1, $2, $3, $4, $5)
RETURNING id, name, email, role, created_at;

-- name: CredentialsByEmail :one
SELECT id, name, email, role, created_at, password_hash
FROM auth_users WHERE email = $1;

-- name: UserByID :one
SELECT id, name, email, role, created_at
FROM auth_users WHERE id = $1;

-- name: CreateSession :one
INSERT INTO auth_sessions (token_hash, user_id, expires_at)
VALUES ($1, $2, now() + interval '24 hours')
RETURNING expires_at;

-- name: UserBySession :one
SELECT u.id, u.name, u.email, u.role, u.created_at
FROM auth_sessions AS s JOIN auth_users AS u ON u.id = s.user_id
WHERE s.token_hash = $1 AND s.expires_at > now();

-- name: DeleteSession :exec
DELETE FROM auth_sessions WHERE token_hash = $1;

-- name: CheckSchema :exec
SELECT 1 FROM auth_users, auth_sessions WHERE FALSE;
