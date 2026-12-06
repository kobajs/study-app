package httpapi

import (
	"context"

	"github.com/kobajs/study-app/backend/internal/store"
)

// ---------- areas ----------

func (s *Server) ListAreas(ctx context.Context, _ ListAreasRequestObject) (ListAreasResponseObject, error) {
	rows, err := s.q.ListAreas(ctx, uid(ctx))
	if err != nil {
		return nil, err
	}
	out := make(ListAreas200JSONResponse, 0, len(rows))
	for _, a := range rows {
		out = append(out, toArea(a))
	}
	return out, nil
}

func (s *Server) CreateArea(ctx context.Context, req CreateAreaRequestObject) (CreateAreaResponseObject, error) {
	weight := 1.0
	if req.Body.Weight != nil {
		weight = *req.Body.Weight
	}
	a, err := s.q.CreateArea(ctx, store.CreateAreaParams{UserID: uid(ctx), Name: req.Body.Name, Weight: weight})
	if err != nil {
		return nil, err
	}
	return CreateArea201JSONResponse(toArea(a)), nil
}

func (s *Server) GetArea(ctx context.Context, req GetAreaRequestObject) (GetAreaResponseObject, error) {
	a, err := s.q.GetArea(ctx, store.GetAreaParams{UserID: uid(ctx), ID: req.Id})
	if err != nil {
		return nil, err
	}
	return GetArea200JSONResponse(toArea(a)), nil
}

func (s *Server) UpdateArea(ctx context.Context, req UpdateAreaRequestObject) (UpdateAreaResponseObject, error) {
	a, err := s.q.UpdateArea(ctx, store.UpdateAreaParams{UserID: uid(ctx), ID: req.Id, Name: req.Body.Name, Weight: req.Body.Weight})
	if err != nil {
		return nil, err
	}
	return UpdateArea200JSONResponse(toArea(a)), nil
}

func (s *Server) DeleteArea(ctx context.Context, req DeleteAreaRequestObject) (DeleteAreaResponseObject, error) {
	n, err := s.q.DeleteArea(ctx, store.DeleteAreaParams{UserID: uid(ctx), ID: req.Id})
	if err := mustAffect(n, err, "area"); err != nil {
		return nil, err
	}
	return DeleteArea204Response{}, nil
}

// ---------- concepts ----------

func (s *Server) ListConcepts(ctx context.Context, req ListConceptsRequestObject) (ListConceptsResponseObject, error) {
	rows, err := s.q.ListConcepts(ctx, store.ListConceptsParams{UserID: uid(ctx), AreaID: req.Params.AreaId})
	if err != nil {
		return nil, err
	}
	out := make(ListConcepts200JSONResponse, 0, len(rows))
	for _, r := range rows {
		c := store.Concept{ID: r.ID, AreaID: r.AreaID, Name: r.Name, Description: r.Description, Provisional: r.Provisional, CreatedAt: r.CreatedAt}
		out = append(out, toConcept(c, r.Stage, r.Due))
	}
	return out, nil
}

func (s *Server) CreateConcept(ctx context.Context, req CreateConceptRequestObject) (CreateConceptResponseObject, error) {
	desc := ""
	if req.Body.Description != nil {
		desc = *req.Body.Description
	}
	if err := s.checkArea(ctx, &req.Body.AreaId); err != nil {
		return nil, err
	}
	c, err := s.q.CreateConcept(ctx, store.CreateConceptParams{UserID: uid(ctx), AreaID: req.Body.AreaId, Name: req.Body.Name, Description: desc})
	if err != nil {
		return nil, err
	}
	full, err := s.concept(ctx, c.ID)
	if err != nil {
		return nil, err
	}
	return CreateConcept201JSONResponse(full), nil
}

func (s *Server) GetConcept(ctx context.Context, req GetConceptRequestObject) (GetConceptResponseObject, error) {
	c, err := s.concept(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	prereqs, err := s.q.ListPrerequisites(ctx, store.ListPrerequisitesParams{UserID: uid(ctx), ConceptID: req.Id})
	if err != nil {
		return nil, err
	}
	links, err := s.q.ListConceptResources(ctx, store.ListConceptResourcesParams{UserID: uid(ctx), ConceptID: req.Id})
	if err != nil {
		return nil, err
	}
	d := ConceptDetail{
		Id: c.Id, AreaId: c.AreaId, Name: c.Name, Description: c.Description,
		Provisional: c.Provisional, Stage: c.Stage, Due: c.Due, CreatedAt: c.CreatedAt,
		Prerequisites: make([]EdgeDetail, 0, len(prereqs)),
		Resources:     make([]ConceptResource, 0, len(links)),
	}
	for _, p := range prereqs {
		d.Prerequisites = append(d.Prerequisites, EdgeDetail{
			PrereqId: p.PrereqID, Kind: EdgeKind(p.Kind), PrereqName: p.PrereqName, PrereqStage: Stage(p.PrereqStage),
		})
	}
	for _, l := range links {
		d.Resources = append(d.Resources, toConceptResource(l))
	}
	return GetConcept200JSONResponse(d), nil
}

func (s *Server) UpdateConcept(ctx context.Context, req UpdateConceptRequestObject) (UpdateConceptResponseObject, error) {
	if err := s.checkArea(ctx, req.Body.AreaId); err != nil {
		return nil, err
	}
	_, err := s.q.UpdateConcept(ctx, store.UpdateConceptParams{
		UserID: uid(ctx), ID: req.Id, AreaID: req.Body.AreaId, Name: req.Body.Name, Description: req.Body.Description,
	})
	if err != nil {
		return nil, err
	}
	c, err := s.concept(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	return UpdateConcept200JSONResponse(c), nil
}

func (s *Server) DeleteConcept(ctx context.Context, req DeleteConceptRequestObject) (DeleteConceptResponseObject, error) {
	n, err := s.q.DeleteConcept(ctx, store.DeleteConceptParams{UserID: uid(ctx), ID: req.Id})
	if err := mustAffect(n, err, "concept"); err != nil {
		return nil, err
	}
	return DeleteConcept204Response{}, nil
}

// concept loads a concept with its effective stage (concept_status view).
func (s *Server) concept(ctx context.Context, id int64) (Concept, error) {
	r, err := s.q.GetConcept(ctx, store.GetConceptParams{UserID: uid(ctx), ID: id})
	if err != nil {
		return Concept{}, notFoundIfNoRows(err, "concept")
	}
	c := store.Concept{ID: r.ID, AreaID: r.AreaID, Name: r.Name, Description: r.Description, Provisional: r.Provisional, CreatedAt: r.CreatedAt}
	return toConcept(c, r.Stage, r.Due), nil
}

// checkArea answers 404 when an area the request names is not the caller's,
// before the foreign key would refuse it with a 400.
func (s *Server) checkArea(ctx context.Context, id *int64) error {
	if id == nil {
		return nil
	}
	_, err := s.q.GetArea(ctx, store.GetAreaParams{UserID: uid(ctx), ID: *id})
	return notFoundIfNoRows(err, "area")
}

// ---------- edges ----------

func (s *Server) AddConceptEdge(ctx context.Context, req AddConceptEdgeRequestObject) (AddConceptEdgeResponseObject, error) {
	if req.Id == req.Body.PrereqId {
		return nil, badRequest("a concept cannot depend on itself")
	}
	var edge store.ConceptEdge
	user := uid(ctx)
	err := s.tx(ctx, func(q *store.Queries) error {
		concept, err := q.GetConcept(ctx, store.GetConceptParams{UserID: user, ID: req.Id})
		if err != nil {
			return notFoundIfNoRows(err, "concept")
		}
		prereq, err := q.GetConcept(ctx, store.GetConceptParams{UserID: user, ID: req.Body.PrereqId})
		if err != nil {
			return notFoundIfNoRows(err, "prerequisite concept")
		}
		cycle, err := q.WouldCreateCycle(ctx, store.WouldCreateCycleParams{UserID: user, ConceptID: req.Id, PrereqID: req.Body.PrereqId})
		if err != nil {
			return err
		}
		if cycle {
			return conflict("%q already depends on %q (directly or transitively); this edge would create a cycle", prereq.Name, concept.Name)
		}
		edge, err = q.UpsertEdge(ctx, store.UpsertEdgeParams{UserID: user, ConceptID: req.Id, PrereqID: req.Body.PrereqId, Kind: string(req.Body.Kind)})
		return err
	})
	if err != nil {
		return nil, err
	}
	return AddConceptEdge201JSONResponse{PrereqId: edge.PrereqID, Kind: EdgeKind(edge.Kind)}, nil
}

func (s *Server) DeleteConceptEdge(ctx context.Context, req DeleteConceptEdgeRequestObject) (DeleteConceptEdgeResponseObject, error) {
	n, err := s.q.DeleteEdge(ctx, store.DeleteEdgeParams{UserID: uid(ctx), ConceptID: req.Id, PrereqID: req.PrereqId})
	if err := mustAffect(n, err, "edge"); err != nil {
		return nil, err
	}
	return DeleteConceptEdge204Response{}, nil
}

// ---------- resources ----------

func (s *Server) ListResources(ctx context.Context, req ListResourcesRequestObject) (ListResourcesResponseObject, error) {
	rows, err := s.q.ListResources(ctx, store.ListResourcesParams{UserID: uid(ctx), Kind: strPtr(req.Params.Kind)})
	if err != nil {
		return nil, err
	}
	out := make(ListResources200JSONResponse, 0, len(rows))
	for _, r := range rows {
		out = append(out, toResource(r))
	}
	return out, nil
}

func (s *Server) CreateResource(ctx context.Context, req CreateResourceRequestObject) (CreateResourceResponseObject, error) {
	r, err := s.q.CreateResource(ctx, store.CreateResourceParams{
		UserID: uid(ctx), Title: req.Body.Title, Url: req.Body.Url, Kind: string(req.Body.Kind), Minutes: int32Ptr(req.Body.Minutes),
	})
	if err != nil {
		return nil, err
	}
	return CreateResource201JSONResponse(toResource(r)), nil
}

func (s *Server) GetResource(ctx context.Context, req GetResourceRequestObject) (GetResourceResponseObject, error) {
	r, err := s.q.GetResource(ctx, store.GetResourceParams{UserID: uid(ctx), ID: req.Id})
	if err != nil {
		return nil, err
	}
	return GetResource200JSONResponse(toResource(r)), nil
}

func (s *Server) UpdateResource(ctx context.Context, req UpdateResourceRequestObject) (UpdateResourceResponseObject, error) {
	setURL, url := patchField(req.Body.Url)
	setMin, minutes := patchField(req.Body.Minutes)
	r, err := s.q.UpdateResource(ctx, store.UpdateResourceParams{
		UserID: uid(ctx), ID: req.Id, Title: req.Body.Title, Kind: strPtr(req.Body.Kind),
		SetUrl: setURL, Url: url, SetMinutes: setMin, Minutes: int32Ptr(minutes),
	})
	if err != nil {
		return nil, err
	}
	return UpdateResource200JSONResponse(toResource(r)), nil
}

func (s *Server) DeleteResource(ctx context.Context, req DeleteResourceRequestObject) (DeleteResourceResponseObject, error) {
	n, err := s.q.DeleteResource(ctx, store.DeleteResourceParams{UserID: uid(ctx), ID: req.Id})
	if err := mustAffect(n, err, "resource"); err != nil {
		return nil, err
	}
	return DeleteResource204Response{}, nil
}

// ---------- concept ↔ resource ----------

func (s *Server) LinkConceptResource(ctx context.Context, req LinkConceptResourceRequestObject) (LinkConceptResourceResponseObject, error) {
	if _, err := s.concept(ctx, req.Id); err != nil {
		return nil, err
	}
	res, err := s.q.GetResource(ctx, store.GetResourceParams{UserID: uid(ctx), ID: req.Body.ResourceId})
	if err != nil {
		return nil, notFoundIfNoRows(err, "resource")
	}
	primary := true
	if req.Body.IsPrimary != nil {
		primary = *req.Body.IsPrimary
	}
	cr, err := s.q.UpsertConceptResource(ctx, store.UpsertConceptResourceParams{
		UserID: uid(ctx), ConceptID: req.Id, ResourceID: res.ID, Segment: req.Body.Segment,
		Minutes: int32Ptr(req.Body.Minutes), IsPrimary: primary,
	})
	if err != nil {
		return nil, err
	}
	return LinkConceptResource201JSONResponse(toConceptResource(store.ListConceptResourcesRow{
		ConceptID: cr.ConceptID, Segment: cr.Segment, SegmentMinutes: cr.Minutes,
		IsPrimary: cr.IsPrimary, Progress: cr.Progress, Resource: res,
	})), nil
}

func (s *Server) UnlinkConceptResource(ctx context.Context, req UnlinkConceptResourceRequestObject) (UnlinkConceptResourceResponseObject, error) {
	n, err := s.q.DeleteConceptResource(ctx, store.DeleteConceptResourceParams{UserID: uid(ctx), ConceptID: req.Id, ResourceID: req.ResourceId})
	if err := mustAffect(n, err, "concept resource link"); err != nil {
		return nil, err
	}
	return UnlinkConceptResource204Response{}, nil
}
