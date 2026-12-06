-- name: CheckConnection :one
SELECT sqlc.arg(probe_id)::uuid AS probe_id;
