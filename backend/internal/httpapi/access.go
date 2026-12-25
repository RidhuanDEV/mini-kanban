package httpapi

import (
	"context"

	"minikanban/backend/internal/auth"
)

// loadActor resolves verified claims to the active user. Live endpoints always read the database.
func (s *Server) loadActor(ctx context.Context, ep Endpoint, claims *auth.Claims) (*Actor, error) {
	return s.Auth.LoadActor(ctx, claims)
}

func (s *Server) authorize(ctx context.Context, ep Endpoint, actor *Actor) error {
	return s.Auth.Authorize(ctx, actor, ep.Permission)
}
