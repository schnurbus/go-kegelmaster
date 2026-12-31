package transaction

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/schnurbus/go-kegelmaster/backend/internal/gameday"
)

func expectPlayerRecalc(mock sqlmock.Sqlmock, playerID, clubID string, sum, want int, now time.Time) {
	mock.ExpectQuery("GetPlayerByIDForUpdate").
		WithArgs(playerID).
		WillReturnRows(playerRows().AddRow(playerID, clubID, nil, "role", "Spieler", 999, 100, nil, false, nil, now, now))
	mock.ExpectQuery("SumPlayerBalanceDelta").
		WithArgs(playerID).
		WillReturnRows(sqlmock.NewRows([]string{"total"}).AddRow(sum))
	mock.ExpectExec("UpdatePlayerBalance").
		WithArgs(want, sqlmock.AnyArg(), playerID).
		WillReturnResult(sqlmock.NewResult(0, 1))
}

func expectClubLockAndSum(mock sqlmock.Sqlmock, clubID string, sum int, now time.Time) {
	mock.ExpectQuery("GetClubByIDForUpdate").
		WithArgs(clubID).
		WillReturnRows(sqlmock.NewRows([]string{"id", "name", "balance", "start_balance", "base_fee", "auto_tip_enabled", "couples_mode_enabled", "user_id", "created_at", "updated_at", "setup_dismissed_at"}).
			AddRow(clubID, "Club", 999, 2000, 0, false, false, uuid.NewString(), now, now, nil))
	mock.ExpectQuery("SumAmountByClubCash").
		WithArgs(clubID).
		WillReturnRows(sqlmock.NewRows([]string{"total"}).AddRow(sum))
}

func TestDelete_RebuildsBalancesInOneTransaction(t *testing.T) {
	repo, mock, done := newTestRepo(t)
	defer done()
	clubID, txID, playerID := uuid.NewString(), uuid.NewString(), testPlayerA
	now := time.Now().UTC()

	mock.ExpectBegin()
	mock.ExpectQuery("GetTransactionByIDForUpdate").
		WithArgs(txID).
		WillReturnRows(storedTxRow(txID, clubID, playerID, "deposit", 500, nil, now, now))
	mock.ExpectExec("DeleteTransaction").WithArgs(txID).WillReturnResult(sqlmock.NewResult(0, 1))
	expectPlayerRecalc(mock, playerID, clubID, -300, -200, now)
	expectClubLockAndSum(mock, clubID, 700, now)
	mock.ExpectExec("UpdateClubBalance").
		WithArgs(2700, sqlmock.AnyArg(), clubID).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	if err := repo.Delete(context.Background(), txID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

// A failing recalculation must bring the deleted booking back.
func TestDelete_RollsBackWhenRecalculationFails(t *testing.T) {
	repo, mock, done := newTestRepo(t)
	defer done()
	clubID, txID, playerID := uuid.NewString(), uuid.NewString(), testPlayerA
	now := time.Now().UTC()
	dbDown := errors.New("db down")

	mock.ExpectBegin()
	mock.ExpectQuery("GetTransactionByIDForUpdate").
		WithArgs(txID).
		WillReturnRows(storedTxRow(txID, clubID, playerID, "deposit", 500, nil, now, now))
	mock.ExpectExec("DeleteTransaction").WithArgs(txID).WillReturnResult(sqlmock.NewResult(0, 1))
	expectPlayerRecalc(mock, playerID, clubID, 0, 100, now)
	expectClubLockAndSum(mock, clubID, 0, now)
	mock.ExpectExec("UpdateClubBalance").WillReturnError(dbDown)
	mock.ExpectRollback()

	if err := repo.Delete(context.Background(), txID); !errors.Is(err, dbDown) {
		t.Fatalf("Delete error = %v, want %v", err, dbDown)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestDelete_RejectsGameDayBooking(t *testing.T) {
	repo, mock, done := newTestRepo(t)
	defer done()
	txID := uuid.NewString()
	now := time.Now().UTC()

	mock.ExpectBegin()
	mock.ExpectQuery("GetTransactionByIDForUpdate").
		WithArgs(txID).
		WillReturnRows(storedTxRow(txID, uuid.NewString(), testPlayerA, "fee", -500, nil, now, now))
	mock.ExpectRollback()

	if err := repo.Delete(context.Background(), txID); !errors.Is(err, ErrNotManual) {
		t.Fatalf("Delete error = %v, want ErrNotManual", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

// The fee is taken back from the balance read under the lock.
func TestDeleteFeeTransaction_UsesLockedBalance(t *testing.T) {
	repo, mock, done := newTestRepo(t)
	defer done()
	clubID, txID, playerID := uuid.NewString(), uuid.NewString(), testPlayerA
	now := time.Now().UTC()

	mock.ExpectBegin()
	mock.ExpectQuery("GetTransactionByIDForUpdate").
		WithArgs(txID).
		WillReturnRows(storedTxRow(txID, clubID, playerID, "fee", -50, nil, now, now))
	mock.ExpectQuery("GetPlayerByIDForUpdate").
		WithArgs(playerID).
		WillReturnRows(playerRow(playerID, clubID, -200, now))
	mock.ExpectExec("UpdatePlayerBalance").
		WithArgs(-150, sqlmock.AnyArg(), playerID).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("DeleteTransaction").WithArgs(txID).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	if err := repo.DeleteFeeTransaction(context.Background(), txID); err != nil {
		t.Fatalf("DeleteFeeTransaction: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

// expectGameDayDelete mocks everything up to the deleted game day row, with
// two bookings of one player.
func expectGameDayDelete(mock sqlmock.Sqlmock, clubID, gameDayID, playerID string, now time.Time) {
	mock.ExpectBegin()
	mock.ExpectQuery("GetPlayersByClubIDForUpdate").
		WithArgs(clubID).
		WillReturnRows(playerRow(playerID, clubID, -550, now))
	mock.ExpectQuery("GetGameDayByID").
		WithArgs(gameDayID).
		WillReturnRows(gameDayRows().AddRow(gameDayID, clubID, now, nil, false, now, now))
	mock.ExpectQuery("ListTransactionsByGameDay").
		WithArgs(gameDayID).
		WillReturnRows(gameDayTxRows().
			AddRow(uuid.NewString(), clubID, playerID, "base_fee", -500, nil, nil, gameDayID, nil, nil, 0, 0, now, now, now, "Spieler").
			AddRow(uuid.NewString(), clubID, playerID, "fee", -50, nil, nil, gameDayID, nil, nil, 0, 0, now, now, now, "Spieler"))
	mock.ExpectExec("DeleteGameDay").WithArgs(gameDayID).WillReturnResult(sqlmock.NewResult(0, 1))
}

func TestDeleteGameDay_RebuildsBalancesInOneTransaction(t *testing.T) {
	repo, mock, done := newTestRepo(t)
	defer done()
	clubID, gameDayID, playerID := uuid.NewString(), uuid.NewString(), testPlayerA
	now := time.Now().UTC()

	expectGameDayDelete(mock, clubID, gameDayID, playerID, now)
	expectPlayerRecalc(mock, playerID, clubID, 0, 100, now)
	expectClubLockAndSum(mock, clubID, 0, now)
	mock.ExpectExec("UpdateClubBalance").
		WithArgs(2000, sqlmock.AnyArg(), clubID).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	if err := repo.DeleteGameDay(context.Background(), clubID, gameDayID); err != nil {
		t.Fatalf("DeleteGameDay: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

// Before, this error was only logged and the game day stayed deleted.
func TestDeleteGameDay_RollsBackWhenRecalculationFails(t *testing.T) {
	repo, mock, done := newTestRepo(t)
	defer done()
	clubID, gameDayID, playerID := uuid.NewString(), uuid.NewString(), testPlayerA
	now := time.Now().UTC()
	dbDown := errors.New("db down")

	expectGameDayDelete(mock, clubID, gameDayID, playerID, now)
	mock.ExpectQuery("GetPlayerByIDForUpdate").WithArgs(playerID).WillReturnError(dbDown)
	mock.ExpectRollback()

	if err := repo.DeleteGameDay(context.Background(), clubID, gameDayID); !errors.Is(err, dbDown) {
		t.Fatalf("DeleteGameDay error = %v, want %v", err, dbDown)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestDeleteGameDay_RejectsGameDayOfOtherClub(t *testing.T) {
	repo, mock, done := newTestRepo(t)
	defer done()
	clubID, gameDayID := uuid.NewString(), uuid.NewString()
	now := time.Now().UTC()

	mock.ExpectBegin()
	mock.ExpectQuery("GetPlayersByClubIDForUpdate").WithArgs(clubID).WillReturnRows(playerRows())
	mock.ExpectQuery("GetGameDayByID").
		WithArgs(gameDayID).
		WillReturnRows(gameDayRows().AddRow(gameDayID, uuid.NewString(), now, nil, false, now, now))
	mock.ExpectRollback()

	if err := repo.DeleteGameDay(context.Background(), clubID, gameDayID); !errors.Is(err, gameday.ErrNotFound) {
		t.Fatalf("DeleteGameDay error = %v, want ErrNotFound", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestRemoveParticipant_RebuildsBalanceInOneTransaction(t *testing.T) {
	repo, mock, done := newTestRepo(t)
	defer done()
	clubID, gameDayID, playerID := uuid.NewString(), uuid.NewString(), testPlayerA
	now := time.Now().UTC()

	mock.ExpectBegin()
	mock.ExpectQuery("GetPlayerByIDForUpdate").
		WithArgs(playerID).
		WillReturnRows(playerRow(playerID, clubID, -550, now))
	mock.ExpectQuery("GetParticipantByGameDayAndPlayer").
		WithArgs(gameDayID, playerID).
		WillReturnRows(sqlmock.NewRows([]string{"id", "game_day_id", "player_id", "created_at", "attended"}).
			AddRow(uuid.NewString(), gameDayID, playerID, now, true))
	mock.ExpectExec("DeleteGameDayParticipant").
		WithArgs(gameDayID, playerID).
		WillReturnResult(sqlmock.NewResult(0, 1))
	expectPlayerRecalc(mock, playerID, clubID, -500, -400, now)
	mock.ExpectCommit()

	if err := repo.RemoveParticipant(context.Background(), clubID, gameDayID, playerID); err != nil {
		t.Fatalf("RemoveParticipant: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}
