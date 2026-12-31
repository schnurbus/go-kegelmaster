package player

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/schnurbus/go-kegelmaster/backend/internal/db"
)

var (
	ErrNotFound = errors.New("player not found")
)

// HasTransactionsError is returned when a player with bookings is to be
// deleted.
type HasTransactionsError struct {
	Count int64
}

func (e *HasTransactionsError) Error() string {
	return fmt.Sprintf("player has %d transactions", e.Count)
}

type Repository struct {
	queries  *db.Queries
	database *sql.DB
}

func NewRepository(dbConn *sql.DB) *Repository {
	return &Repository{
		queries:  db.New(dbConn),
		database: dbConn,
	}
}

type CreatePlayerParams struct {
	ClubID       string
	UserID       *string
	RoleID       string
	Name         string
	Balance      int
	StartBalance int
	Gender       *string
	Inactive     bool
}

func (r *Repository) Create(ctx context.Context, params CreatePlayerParams) (Player, error) {
	now := time.Now().UTC()
	id := uuid.NewString()

	var gender sql.NullString
	if params.Gender != nil && *params.Gender != "" {
		gender = sql.NullString{String: *params.Gender, Valid: true}
	}
	dbPlayer, err := r.queries.CreatePlayer(ctx, db.CreatePlayerParams{
		ID:           id,
		ClubID:       params.ClubID,
		UserID:       params.UserID,
		RoleID:       params.RoleID,
		Name:         params.Name,
		Balance:      int32(params.Balance),
		StartBalance: int32(params.StartBalance),
		Gender:       gender,
		Inactive:     params.Inactive,
		PartnerID:    nil,
		CreatedAt:    now,
		UpdatedAt:    now,
	})
	if err != nil {
		return Player{}, err
	}

	return dbPlayerToPlayer(dbPlayer), nil
}

func (r *Repository) GetByID(ctx context.Context, id string) (Player, error) {
	dbPlayer, err := r.queries.GetPlayerByID(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return Player{}, ErrNotFound
	}
	if err != nil {
		return Player{}, err
	}

	return dbPlayerToPlayer(dbPlayer), nil
}

func (r *Repository) GetByClubID(ctx context.Context, clubID string) ([]Player, error) {
	dbPlayers, err := r.queries.GetPlayersByClubID(ctx, clubID)
	if err != nil {
		return nil, err
	}

	players := make([]Player, len(dbPlayers))
	for i, dbPlayer := range dbPlayers {
		players[i] = dbPlayerToPlayer(dbPlayer)
	}

	return players, nil
}

func (r *Repository) GetByUserIDAndClubID(ctx context.Context, userID, clubID string) (Player, error) {
	dbPlayer, err := r.queries.GetPlayerByUserIDAndClubID(ctx, db.GetPlayerByUserIDAndClubIDParams{
		UserID: &userID,
		ClubID: clubID,
	})
	if errors.Is(err, sql.ErrNoRows) {
		return Player{}, ErrNotFound
	}
	if err != nil {
		return Player{}, err
	}

	return dbPlayerToPlayer(dbPlayer), nil
}

// CountByClubIDGroupByRoleID returns the number of players per role_id for the given club.
// Roles with zero players are not in the map (use 0 as default when building the response).
func (r *Repository) CountByClubIDGroupByRoleID(ctx context.Context, clubID string) (map[string]int64, error) {
	rows, err := r.queries.CountPlayersByRoleIDForClub(ctx, clubID)
	if err != nil {
		return nil, err
	}
	out := make(map[string]int64, len(rows))
	for _, row := range rows {
		out[row.RoleID] = row.Count
	}
	return out, nil
}

// dbPlayerToPlayer converts a db.Player to a player.Player
func dbPlayerToPlayer(dbPlayer db.Player) Player {
	var gender *string
	if dbPlayer.Gender.Valid {
		gender = &dbPlayer.Gender.String
	}
	return Player{
		ID:           dbPlayer.ID,
		ClubID:       dbPlayer.ClubID,
		UserID:       dbPlayer.UserID,
		RoleID:       dbPlayer.RoleID,
		Name:         dbPlayer.Name,
		Balance:      int(dbPlayer.Balance),
		StartBalance: int(dbPlayer.StartBalance),
		Gender:       gender,
		Inactive:     dbPlayer.Inactive,
		PartnerID:    dbPlayer.PartnerID,
		CreatedAt:    dbPlayer.CreatedAt,
		UpdatedAt:    dbPlayer.UpdatedAt,
	}
}

// UpdatePlayerParams holds fields for updating a player.
// Inactive: nil = keep existing value (avoids flipping inactive→active on partial updates).
// PartnerID: nil = keep existing; non-nil (including empty string for "clear") set in handler.
type UpdatePlayerParams struct {
	ID           string
	Name         string
	StartBalance *int // nil = do not change; the balance moves by the difference
	RoleID       string
	Gender       *string
	Inactive     *bool   // nil = do not change; non-nil = set to value
	PartnerID    *string // optional partner (Paar-Modus)
}

func (r *Repository) Update(ctx context.Context, params UpdatePlayerParams) (Player, error) {
	now := time.Now().UTC()

	inactive := false
	if params.Inactive != nil {
		inactive = *params.Inactive
	} else {
		existing, err := r.queries.GetPlayerByID(ctx, params.ID)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return Player{}, ErrNotFound
			}
			return Player{}, err
		}
		inactive = existing.Inactive
	}

	var gender sql.NullString
	if params.Gender != nil && *params.Gender != "" {
		gender = sql.NullString{String: *params.Gender, Valid: true}
	}
	var startBalance sql.NullInt32
	if params.StartBalance != nil {
		startBalance = sql.NullInt32{Int32: int32(*params.StartBalance), Valid: true}
	}
	dbPlayer, err := r.queries.UpdatePlayer(ctx, db.UpdatePlayerParams{
		ID:           params.ID,
		Name:         params.Name,
		StartBalance: startBalance,
		RoleID:       params.RoleID,
		Gender:       gender,
		Inactive:     inactive,
		PartnerID:    params.PartnerID,
		UpdatedAt:    now,
	})
	if errors.Is(err, sql.ErrNoRows) {
		return Player{}, ErrNotFound
	}
	if err != nil {
		return Player{}, err
	}

	return dbPlayerToPlayer(dbPlayer), nil
}

// Delete deletes a player without bookings. transactions.player_id cascades, so
// deleting a player with bookings would also remove deposits from the ledger
// while the money stays in the till. The row lock blocks new bookings for the
// player between the count and the delete.
func (r *Repository) Delete(ctx context.Context, id string) error {
	tx, err := r.database.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	qtx := r.queries.WithTx(tx)

	p, err := qtx.GetPlayerByIDForUpdate(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	count, err := qtx.CountTransactionsByPlayer(ctx, db.CountTransactionsByPlayerParams{
		ClubID:   p.ClubID,
		PlayerID: &id,
	})
	if err != nil {
		return err
	}
	if count > 0 {
		return &HasTransactionsError{Count: count}
	}
	if err := qtx.DeletePlayer(ctx, id); err != nil {
		return err
	}
	return tx.Commit()
}
