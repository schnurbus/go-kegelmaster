package transaction

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/schnurbus/go-kegelmaster/backend/internal/club"
	"github.com/schnurbus/go-kegelmaster/backend/internal/db"
	"github.com/schnurbus/go-kegelmaster/backend/internal/gameday"
	"github.com/schnurbus/go-kegelmaster/backend/internal/player"
)

// Deleting bookings and rebuilding balances. Everything here runs in one
// database transaction: either the bookings are gone and the balances match
// the remaining ledger, or nothing changed.
//
// Lock order, as in the other booking paths: the edited booking, players by ID,
// then the club.

// inTx runs fn in one database transaction and commits if it succeeds.
func (r *Repository) inTx(ctx context.Context, fn func(qtx *db.Queries) error) error {
	tx, err := r.database.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback()
	if err := fn(r.queries.WithTx(tx)); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("failed to commit transaction: %w", err)
	}
	return nil
}

// recalculatePlayer sets the player balance to start_balance + SUM(amount) of
// the bookings that affect it (base_fee, fee, deposit). The row lock comes
// first and the sum is a separate statement: only then does the sum include
// bookings committed while waiting for the lock.
func recalculatePlayer(ctx context.Context, qtx *db.Queries, playerID string, now time.Time) error {
	p, err := qtx.GetPlayerByIDForUpdate(ctx, playerID)
	if errors.Is(err, sql.ErrNoRows) {
		return player.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("failed to get player: %w", err)
	}
	sum, err := qtx.SumPlayerBalanceDelta(ctx, &playerID)
	if err != nil {
		return fmt.Errorf("failed to sum player transactions: %w", err)
	}
	if err := qtx.UpdatePlayerBalance(ctx, db.UpdatePlayerBalanceParams{
		ID:        playerID,
		Balance:   p.StartBalance + int32(sum),
		UpdatedAt: now,
	}); err != nil {
		return fmt.Errorf("failed to update player balance: %w", err)
	}
	return nil
}

// recalculateClub sets the club balance to start_balance + SUM(amount) of the
// bookings that affect the till (deposit, tip, expense). Locking works as in
// recalculatePlayer.
func recalculateClub(ctx context.Context, qtx *db.Queries, clubID string, now time.Time) error {
	c, err := qtx.GetClubByIDForUpdate(ctx, clubID)
	if errors.Is(err, sql.ErrNoRows) {
		return club.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("failed to get club: %w", err)
	}
	sum, err := qtx.SumAmountByClubCash(ctx, clubID)
	if err != nil {
		return fmt.Errorf("failed to sum club transactions: %w", err)
	}
	if err := qtx.UpdateClubBalance(ctx, db.UpdateClubBalanceParams{
		ID:        clubID,
		Balance:   c.StartBalance + int32(sum),
		UpdatedAt: now,
	}); err != nil {
		return fmt.Errorf("failed to update club balance: %w", err)
	}
	return nil
}

// RecalculatePlayerBalance rebuilds the player balance from the ledger.
func (r *Repository) RecalculatePlayerBalance(ctx context.Context, playerID string) error {
	return r.inTx(ctx, func(qtx *db.Queries) error {
		return recalculatePlayer(ctx, qtx, playerID, time.Now())
	})
}

// RecalculateClubBalance rebuilds the club balance from the ledger.
func (r *Repository) RecalculateClubBalance(ctx context.Context, clubID string) error {
	return r.inTx(ctx, func(qtx *db.Queries) error {
		return recalculateClub(ctx, qtx, clubID, time.Now())
	})
}

// Delete deletes a manual transaction and rebuilds the affected balances.
func (r *Repository) Delete(ctx context.Context, id string) error {
	return r.inTx(ctx, func(qtx *db.Queries) error {
		// The row lock keeps a concurrent edit from moving the booking to
		// another player in the meantime.
		tx, err := lockTransaction(ctx, qtx, id)
		if err != nil {
			return err
		}
		if !TransactionType(tx.TransactionType).IsManual() {
			return ErrNotManual
		}
		if err := qtx.DeleteTransaction(ctx, id); err != nil {
			return fmt.Errorf("failed to delete transaction: %w", err)
		}
		now := time.Now()
		if tx.PlayerID != nil {
			if err := recalculatePlayer(ctx, qtx, *tx.PlayerID, now); err != nil {
				return err
			}
		}
		return recalculateClub(ctx, qtx, tx.ClubID, now)
	})
}

// DeleteFeeTransaction deletes a fee or base_fee transaction and takes it back
// from the player balance. Used when updating fee counts so that re-import
// remains idempotent.
func (r *Repository) DeleteFeeTransaction(ctx context.Context, id string) error {
	return r.inTx(ctx, func(qtx *db.Queries) error {
		tx, err := lockTransaction(ctx, qtx, id)
		if err != nil {
			return err
		}
		txType := TransactionType(tx.TransactionType)
		if txType != TransactionTypeFee && txType != TransactionTypeBaseFee {
			return ErrNotManual
		}
		if tx.PlayerID != nil {
			p, err := lockPlayer(ctx, qtx, *tx.PlayerID, tx.ClubID)
			if err != nil {
				return err
			}
			// The fee amount is negative (debt), so this reduces the debt.
			if err := qtx.UpdatePlayerBalance(ctx, db.UpdatePlayerBalanceParams{
				ID:        p.ID,
				Balance:   p.Balance - tx.Amount,
				UpdatedAt: time.Now(),
			}); err != nil {
				return fmt.Errorf("failed to revert player balance: %w", err)
			}
		}
		if err := qtx.DeleteTransaction(ctx, id); err != nil {
			return fmt.Errorf("failed to delete transaction: %w", err)
		}
		return nil
	})
}

// DeleteGameDay deletes a game day with everything attached to it (the
// bookings go by cascade) and rebuilds the affected balances.
func (r *Repository) DeleteGameDay(ctx context.Context, clubID, gameDayID string) error {
	return r.inTx(ctx, func(qtx *db.Queries) error {
		// Lock the players before the game day row, like SaveGameDayWithCharges.
		// It also keeps new fees off this game day until it is gone.
		if _, err := qtx.GetPlayersByClubIDForUpdate(ctx, clubID); err != nil {
			return fmt.Errorf("failed to lock players: %w", err)
		}
		gd, err := qtx.GetGameDayByID(ctx, gameDayID)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && gd.ClubID != clubID) {
			return gameday.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("failed to get game day: %w", err)
		}
		// The cascade removes the bookings, so note the players first.
		txs, err := qtx.ListTransactionsByGameDay(ctx, &gameDayID)
		if err != nil {
			return fmt.Errorf("failed to list transactions: %w", err)
		}
		if err := qtx.DeleteGameDay(ctx, gameDayID); err != nil {
			return fmt.Errorf("failed to delete game day: %w", err)
		}

		now := time.Now()
		done := make(map[string]bool)
		for _, tx := range txs {
			if tx.PlayerID == nil || done[*tx.PlayerID] {
				continue
			}
			done[*tx.PlayerID] = true
			if err := recalculatePlayer(ctx, qtx, *tx.PlayerID, now); err != nil {
				return err
			}
		}
		return recalculateClub(ctx, qtx, clubID, now)
	})
}

// RemoveParticipant removes a player from a game day. Their fees and the fee
// bookings go by cascade; the player balance is rebuilt. Fees do not change
// the club balance.
func (r *Repository) RemoveParticipant(ctx context.Context, clubID, gameDayID, playerID string) error {
	return r.inTx(ctx, func(qtx *db.Queries) error {
		if _, err := lockPlayer(ctx, qtx, playerID, clubID); err != nil {
			if errors.Is(err, player.ErrNotFound) || errors.Is(err, ErrPlayerNotInClub) {
				return gameday.ErrParticipantNotFound
			}
			return err
		}
		_, err := qtx.GetParticipantByGameDayAndPlayer(ctx, db.GetParticipantByGameDayAndPlayerParams{
			GameDayID: gameDayID,
			PlayerID:  playerID,
		})
		if errors.Is(err, sql.ErrNoRows) {
			return gameday.ErrParticipantNotFound
		}
		if err != nil {
			return fmt.Errorf("failed to get participant: %w", err)
		}
		if err := qtx.DeleteGameDayParticipant(ctx, db.DeleteGameDayParticipantParams{
			GameDayID: gameDayID,
			PlayerID:  playerID,
		}); err != nil {
			return fmt.Errorf("failed to delete participant: %w", err)
		}
		return recalculatePlayer(ctx, qtx, playerID, time.Now())
	})
}

func lockTransaction(ctx context.Context, qtx *db.Queries, id string) (db.Transaction, error) {
	tx, err := qtx.GetTransactionByIDForUpdate(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return db.Transaction{}, ErrNotFound
	}
	if err != nil {
		return db.Transaction{}, fmt.Errorf("failed to get transaction: %w", err)
	}
	return tx, nil
}
