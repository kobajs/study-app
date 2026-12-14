package httpapi

import (
	"context"
	"encoding/json"

	"github.com/kobajs/study-app/backend/internal/starter"
	"github.com/kobajs/study-app/backend/internal/store"
)

func (s *Server) GetMe(ctx context.Context, _ GetMeRequestObject) (GetMeResponseObject, error) {
	// The stored row, so local runs (a fixed user in the context) show it too.
	u, err := s.q.GetUser(ctx, uid(ctx))
	if err != nil {
		return nil, err
	}
	return GetMe200JSONResponse(toUser(u)), nil
}

func (s *Server) ListUsers(ctx context.Context, _ ListUsersRequestObject) (ListUsersResponseObject, error) {
	if err := requireAdmin(ctx); err != nil {
		return nil, err
	}
	rows, err := s.q.ListUsers(ctx)
	if err != nil {
		return nil, err
	}
	out := make(ListUsers200JSONResponse, 0, len(rows))
	for _, u := range rows {
		out = append(out, toUser(u))
	}
	return out, nil
}

func (s *Server) UpdateUser(ctx context.Context, req UpdateUserRequestObject) (UpdateUserResponseObject, error) {
	if err := requireAdmin(ctx); err != nil {
		return nil, err
	}
	if req.Id == uid(ctx) {
		return nil, conflict("you cannot change your own status")
	}
	u, err := s.q.SetUserStatus(ctx, store.SetUserStatusParams{ID: req.Id, Status: string(req.Body.Status)})
	if err != nil {
		return nil, notFoundIfNoRows(err, "user")
	}
	return UpdateUser200JSONResponse(toUser(u)), nil
}

func requireAdmin(ctx context.Context) error {
	if currentUser(ctx).Role != roleAdmin {
		return forbidden("only admins can manage users")
	}
	return nil
}

// ImportStarterCatalog imports the bundled starter catalog into the caller's
// catalog, through the same import as POST /catalog/import.
func (s *Server) ImportStarterCatalog(ctx context.Context, _ ImportStarterCatalogRequestObject) (ImportStarterCatalogResponseObject, error) {
	var in CatalogImport
	if err := json.Unmarshal(starter.JSON, &in); err != nil {
		return nil, err
	}
	report, err := s.importCatalog(ctx, in, false)
	if err != nil {
		return nil, err
	}
	return ImportStarterCatalog200JSONResponse(report), nil
}

func toUser(u store.User) User {
	return User{Id: u.ID, Email: u.Email, Role: UserRole(u.Role), Status: UserStatus(u.Status), CreatedAt: u.CreatedAt}
}
