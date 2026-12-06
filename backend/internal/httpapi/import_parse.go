package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"

	"github.com/kobajs/study-app/backend/internal/ai"
	"github.com/kobajs/study-app/backend/internal/store"
)

// ParseCatalogImport asks the AI to turn free text into a CatalogImport.
// Nothing is stored: the user reviews the result and imports it.
func (s *Server) ParseCatalogImport(ctx context.Context, req ParseCatalogImportRequestObject) (ParseCatalogImportResponseObject, error) {
	areas, err := s.q.ListAreas(ctx, uid(ctx))
	if err != nil {
		return nil, err
	}
	concepts, err := s.q.ListConcepts(ctx, store.ListConceptsParams{UserID: uid(ctx)})
	if err != nil {
		return nil, err
	}
	areaNames := make(map[int64]string, len(areas))
	in := ai.CatalogRequest{Text: req.Body.Text, Areas: make([]string, 0, len(areas))}
	for _, a := range areas {
		areaNames[a.ID] = a.Name
		in.Areas = append(in.Areas, a.Name)
	}
	for _, c := range concepts {
		in.Existing = append(in.Existing, ai.ExistingConcept{Area: areaNames[c.AreaID], Name: c.Name})
	}

	if s.ai == nil {
		return nil, badGateway("AI is not configured on this server")
	}
	if err := s.takeAICall(ctx); err != nil {
		return nil, err
	}
	catalog, err := s.ai.ParseCatalog(ctx, in)
	if err != nil {
		slog.ErrorContext(ctx, "parse catalog", "err", err)
		var nc *ai.NotConfiguredError
		if errors.As(err, &nc) {
			return nil, badGateway("AI is not set up on the server: " + nc.Hint)
		}
		if errors.Is(err, ai.ErrTooLong) {
			return nil, badGateway("the text is too long to convert at once; split it into smaller parts")
		}
		return nil, badGateway("the AI provider failed; try again")
	}
	if len(catalog.Concepts) == 0 {
		return nil, badGateway("the AI found no concepts in the text")
	}

	// ai.Catalog has the same JSON shape as CatalogImport.
	raw, err := json.Marshal(catalog)
	if err != nil {
		return nil, err
	}
	var out CatalogImport
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return ParseCatalogImport200JSONResponse(out), nil
}
