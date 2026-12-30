-- name: CreatePlayer :one
INSERT INTO players (
    id,
    club_id,
    user_id,
    role_id,
    name,
    balance,
    start_balance,
    gender,
    inactive,
    partner_id,
    created_at,
    updated_at
) VALUES (
    $1,
    $2,
    $3,
    $4,
    $5,
    $6,
    $7,
    $8,
    $9,
    $10,
    $11,
    $12
)
RETURNING *;

-- name: GetPlayerByID :one
SELECT * FROM players
WHERE id = $1;

-- name: GetPlayerByIDForUpdate :one
SELECT * FROM players
WHERE id = $1
FOR UPDATE;

-- name: GetPlayersByClubID :many
SELECT * FROM players
WHERE club_id = $1
ORDER BY created_at DESC;

-- name: GetPlayersByClubIDForUpdate :many
SELECT * FROM players
WHERE club_id = $1
ORDER BY id
FOR UPDATE;

-- UpdatePlayer never sets the balance: it moves by the change of start_balance
-- in the same statement, so concurrent bookings are not overwritten. A NULL
-- start_balance keeps the stored one. user_id only changes via invitations.
-- name: UpdatePlayer :one
UPDATE players
SET
    name = sqlc.arg(name),
    balance = balance + COALESCE(sqlc.narg(start_balance)::integer, start_balance) - start_balance,
    start_balance = COALESCE(sqlc.narg(start_balance)::integer, start_balance),
    role_id = sqlc.arg(role_id),
    gender = sqlc.arg(gender),
    inactive = sqlc.arg(inactive),
    partner_id = sqlc.arg(partner_id),
    updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: UpdatePlayerBalance :exec
UPDATE players
SET balance = $1, updated_at = $2
WHERE id = $3;

-- name: DeletePlayer :exec
DELETE FROM players
WHERE id = $1;

-- name: GetPlayerByUserIDAndClubID :one
SELECT * FROM players
WHERE user_id = $1 AND club_id = $2;

-- name: CountPlayersByRoleIDForClub :many
SELECT role_id, COUNT(*) AS count
FROM players
WHERE club_id = $1
GROUP BY role_id;

-- name: LinkPlayerToUser :execrows
UPDATE players
SET user_id = $1, updated_at = $2
WHERE id = $3
  AND user_id IS NULL;
