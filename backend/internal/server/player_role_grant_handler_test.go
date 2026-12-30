package server

import (
	"net/http"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"

	"github.com/schnurbus/go-kegelmaster/backend/internal/role"
)

// roleGrantFixture is a club whose caller is a Kassenwart: players
// list/view/create/update, but roles only list/view.
type roleGrantFixture struct {
	mock                                    sqlmock.Sqlmock
	userID, clubID, ownPlayerID, ownRoleID  string
	targetPlayerID, memberRoleID, chiefRole string
	now                                     time.Time
}

func newRoleGrantFixture(mock sqlmock.Sqlmock) roleGrantFixture {
	return roleGrantFixture{
		mock: mock, now: time.Now().UTC(),
		userID: uuid.NewString(), clubID: uuid.NewString(), ownPlayerID: uuid.NewString(), ownRoleID: uuid.NewString(),
		targetPlayerID: uuid.NewString(), memberRoleID: uuid.NewString(), chiefRole: uuid.NewString(),
	}
}

func (f roleGrantFixture) expectUser() {
	f.mock.ExpectQuery(`SELECT id, email, password_hash`).WithArgs(f.userID).
		WillReturnRows(sqlmock.NewRows(userColumns).AddRow(f.userID, "kasse@example.com", "hash", f.now, f.now, nil, false, false, nil, nil, nil, nil, nil))
}

func (f roleGrantFixture) expectOwnPlayer() {
	f.mock.ExpectQuery(`FROM players`).WithArgs(f.userID, f.clubID).
		WillReturnRows(sqlmock.NewRows(playerCols).AddRow(f.ownPlayerID, f.clubID, f.userID, f.ownRoleID, "Kasse", 0, 0, nil, false, nil, f.now, f.now))
}

func (f roleGrantFixture) expectPermission(entity role.EntityType, perm role.PermissionType, granted bool) {
	f.mock.ExpectQuery(`FROM clubs`).WithArgs(f.clubID).
		WillReturnRows(sqlmock.NewRows(clubCols).AddRow(f.clubID, "KC Test", 0, 0, 0, true, false, uuid.NewString(), f.now, f.now, nil))
	f.expectOwnPlayer()
	f.mock.ExpectQuery(`SELECT COUNT\(\*\) > 0`).WithArgs(f.ownRoleID, string(entity), string(perm)).
		WillReturnRows(sqlmock.NewRows([]string{"granted"}).AddRow(granted))
}

func (f roleGrantFixture) expectPlayer(id string, userID any, roleID string) {
	f.mock.ExpectQuery(`FROM players`).WithArgs(id).
		WillReturnRows(sqlmock.NewRows(playerCols).AddRow(id, f.clubID, userID, roleID, "Spieler", 0, 0, nil, false, nil, f.now, f.now))
}

func (f roleGrantFixture) expectRole(id string) {
	f.mock.ExpectQuery(`FROM roles`).WithArgs(id).
		WillReturnRows(sqlmock.NewRows(roleCols).AddRow(id, f.clubID, "Rolle", true, f.now, f.now))
}

func (f roleGrantFixture) expectRolePermissions(roleID string, perms ...[2]string) {
	rows := sqlmock.NewRows([]string{"id", "role_id", "entity_type", "permission_type", "created_at"})
	for _, p := range perms {
		rows.AddRow(uuid.NewString(), roleID, p[0], p[1], f.now)
	}
	f.mock.ExpectQuery(`FROM role_permissions`).WithArgs(roleID).WillReturnRows(rows)
}

// expectGrantCheck covers requireMayGrantRole for a caller without roles:update.
func (f roleGrantFixture) expectGrantCheck(roleID string, target ...[2]string) {
	f.expectPermission(role.EntityTypeRoles, role.PermissionTypeUpdate, false)
	f.expectOwnPlayer()
	f.expectRolePermissions(f.ownRoleID, [2]string{"players", "list"}, [2]string{"players", "update"}, [2]string{"roles", "list"})
	f.expectRolePermissions(roleID, target...)
}

func (f roleGrantFixture) run(t *testing.T, srv *Server, token, method, path, body string, want int) {
	t.Helper()
	req := mustJSONRequest(t, method, "/api/clubs/"+f.clubID+"/players"+path, body)
	req.AddCookie(&http.Cookie{Name: authCookieName, Value: token})
	resp := doRequest(t, srv, req)
	defer resp.Body.Close()
	if resp.StatusCode != want {
		t.Fatalf("expected %d, got %d", want, resp.StatusCode)
	}
	if err := f.mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestUpdatePlayer_RoleChangeNeedsRolesUpdate(t *testing.T) {
	srv, mock, authSvc := newTestServer(t)
	f := newRoleGrantFixture(mock)
	token, _ := authSvc.GenerateToken(f.userID, true)

	f.expectUser()
	f.expectPermission(role.EntityTypePlayers, role.PermissionTypeUpdate, true)
	f.expectPlayer(f.ownPlayerID, f.userID, f.ownRoleID)
	f.expectPermission(role.EntityTypeRoles, role.PermissionTypeUpdate, false)

	f.run(t, srv, token, http.MethodPut, "/"+f.ownPlayerID, `{"name":"Kasse","role_id":"`+f.chiefRole+`"}`, http.StatusForbidden)
}

func TestUpdatePlayer_RoleChangeWithRolesUpdate(t *testing.T) {
	srv, mock, authSvc := newTestServer(t)
	f := newRoleGrantFixture(mock)
	token, _ := authSvc.GenerateToken(f.userID, true)

	f.expectUser()
	f.expectPermission(role.EntityTypePlayers, role.PermissionTypeUpdate, true)
	f.expectPlayer(f.targetPlayerID, nil, f.memberRoleID)
	f.expectPermission(role.EntityTypeRoles, role.PermissionTypeUpdate, true)
	f.expectRole(f.chiefRole)
	mock.ExpectQuery(`UPDATE players`).
		WithArgs("Neu", nil, f.chiefRole, sqlmock.AnyArg(), false, nil, sqlmock.AnyArg(), f.targetPlayerID).
		WillReturnRows(sqlmock.NewRows(playerCols).AddRow(f.targetPlayerID, f.clubID, nil, f.chiefRole, "Neu", 0, 0, nil, false, nil, f.now, f.now))

	f.run(t, srv, token, http.MethodPut, "/"+f.targetPlayerID, `{"name":"Neu","role_id":"`+f.chiefRole+`"}`, http.StatusOK)
}

func TestUpdatePlayer_UnchangedRoleNeedsNoRolesUpdate(t *testing.T) {
	srv, mock, authSvc := newTestServer(t)
	f := newRoleGrantFixture(mock)
	token, _ := authSvc.GenerateToken(f.userID, true)

	f.expectUser()
	f.expectPermission(role.EntityTypePlayers, role.PermissionTypeUpdate, true)
	f.expectPlayer(f.targetPlayerID, nil, f.chiefRole)
	mock.ExpectQuery(`UPDATE players`).
		WithArgs("Neu", nil, f.chiefRole, sqlmock.AnyArg(), false, nil, sqlmock.AnyArg(), f.targetPlayerID).
		WillReturnRows(sqlmock.NewRows(playerCols).AddRow(f.targetPlayerID, f.clubID, nil, f.chiefRole, "Neu", 0, 0, nil, false, nil, f.now, f.now))

	f.run(t, srv, token, http.MethodPut, "/"+f.targetPlayerID, `{"name":"Neu","role_id":"`+f.chiefRole+`"}`, http.StatusOK)
}

func TestUpdatePlayer_CannotRelinkUser(t *testing.T) {
	srv, mock, authSvc := newTestServer(t)
	f := newRoleGrantFixture(mock)
	token, _ := authSvc.GenerateToken(f.userID, true)

	f.expectUser()
	f.expectPermission(role.EntityTypePlayers, role.PermissionTypeUpdate, true)
	f.expectPlayer(f.targetPlayerID, nil, f.chiefRole)

	f.run(t, srv, token, http.MethodPut, "/"+f.targetPlayerID, `{"name":"Neu","role_id":"`+f.chiefRole+`","user_id":"`+f.userID+`"}`, http.StatusBadRequest)
}

func TestCreatePlayer_RoleBeyondOwnRights(t *testing.T) {
	srv, mock, authSvc := newTestServer(t)
	f := newRoleGrantFixture(mock)
	token, _ := authSvc.GenerateToken(f.userID, true)

	f.expectUser()
	f.expectPermission(role.EntityTypePlayers, role.PermissionTypeCreate, true)
	f.expectRole(f.chiefRole)
	f.expectGrantCheck(f.chiefRole, [2]string{"players", "list"}, [2]string{"roles", "update"})

	f.run(t, srv, token, http.MethodPost, "", `{"name":"Neu","role_id":"`+f.chiefRole+`"}`, http.StatusForbidden)
}

func TestCreatePlayer_RoleWithinOwnRights(t *testing.T) {
	srv, mock, authSvc := newTestServer(t)
	f := newRoleGrantFixture(mock)
	token, _ := authSvc.GenerateToken(f.userID, true)

	f.expectUser()
	f.expectPermission(role.EntityTypePlayers, role.PermissionTypeCreate, true)
	f.expectRole(f.memberRoleID)
	f.expectGrantCheck(f.memberRoleID, [2]string{"players", "list"}, [2]string{"roles", "list"})
	mock.ExpectQuery(`INSERT INTO players`).
		WillReturnRows(sqlmock.NewRows(playerCols).AddRow(f.targetPlayerID, f.clubID, nil, f.memberRoleID, "Neu", 0, 0, nil, false, nil, f.now, f.now))

	f.run(t, srv, token, http.MethodPost, "", `{"name":"Neu","role_id":"`+f.memberRoleID+`"}`, http.StatusCreated)
}

func TestInvitePlayer_RoleBeyondOwnRights(t *testing.T) {
	srv, mock, authSvc := newTestServer(t)
	f := newRoleGrantFixture(mock)
	token, _ := authSvc.GenerateToken(f.userID, true)

	f.expectUser()
	f.expectPermission(role.EntityTypePlayers, role.PermissionTypeUpdate, true)
	f.expectPlayer(f.targetPlayerID, nil, f.chiefRole)
	f.expectGrantCheck(f.chiefRole, [2]string{"roles", "update"})

	f.run(t, srv, token, http.MethodPost, "/"+f.targetPlayerID+"/invite", `{"email":"zweit@example.com"}`, http.StatusForbidden)
}
