package ai

import (
	"encoding/json"
	"fmt"
	"strings"
)

// CatalogRequest asks for the catalog described in Text. Existing lists the
// concepts already in the catalog, so the model can reuse their names.
type CatalogRequest struct {
	Text     string
	Areas    []string
	Existing []ExistingConcept
}

type ExistingConcept struct {
	Area string
	Name string
}

// Catalog mirrors the API's CatalogImport; the JSON tags are the same.
type Catalog struct {
	Concepts []CatalogConcept `json:"concepts"`
}

type CatalogConcept struct {
	Area        string            `json:"area"`
	Name        string            `json:"name"`
	Description string            `json:"description,omitempty"`
	Requires    []CatalogPrereq   `json:"requires,omitempty"`
	Resources   []CatalogResource `json:"resources,omitempty"`
}

type CatalogPrereq struct {
	Name string `json:"name"`
	Area string `json:"area,omitempty"`
	Kind string `json:"kind"` // hard | soft
}

type CatalogResource struct {
	Title          string `json:"title"`
	Kind           string `json:"kind"` // video | reading | practice
	URL            string `json:"url,omitempty"`
	Minutes        int    `json:"minutes,omitempty"`
	Segment        string `json:"segment,omitempty"`
	SegmentMinutes int    `json:"segment_minutes,omitempty"`
}

const catalogSystemPrompt = `You turn free text into the catalog of a personal study app. The text may be a reading list, a course outline, a book's table of contents, or a CSV or Notion export.

The catalog is a list of concepts. A concept is one idea worth a lesson ("Replication", "Consistent hashing", "Two pointers"), grouped in an area ("Distributed systems", "Leetcode"). Each concept may have:
- resources: material that teaches it. kind is "video", "reading" (books, articles, docs) or "practice" (exercises, Leetcode problems, projects). segment is the part that covers the concept ("ch. 5", "12:30–25:00", "problem #146"); a book or course split into chapters is one resource (same title) with a different segment per concept. minutes is the length of the whole resource, segment_minutes the length of the segment; give them only when the text states or clearly implies them.
- requires: prerequisite concepts, by name. kind "hard" means it must be learned well first; "soft" means it only helps to have seen it. Use "soft" unless the text makes the dependency clear. Never make a concept require itself, and avoid cycles.

Rules:
- Only include what the text supports; do not invent resources, URLs or durations.
- Reuse the exact names of existing areas and concepts when the text refers to them, including in requires.
- Keep names short and in English. description is one sentence, or empty.
- Every concept that is required must exist, either in your output or among the existing concepts.`

var catalogSchema = map[string]any{
	"type":                 "object",
	"additionalProperties": false,
	"required":             []string{"concepts"},
	"properties": map[string]any{
		"concepts": map[string]any{
			"type": "array",
			"items": map[string]any{
				"type":                 "object",
				"additionalProperties": false,
				"required":             []string{"area", "name", "description", "requires", "resources"},
				"properties": map[string]any{
					"area":        map[string]any{"type": "string"},
					"name":        map[string]any{"type": "string"},
					"description": map[string]any{"type": "string"},
					"requires": map[string]any{
						"type": "array",
						"items": map[string]any{
							"type":                 "object",
							"additionalProperties": false,
							"required":             []string{"name", "kind"},
							"properties": map[string]any{
								"name": map[string]any{"type": "string"},
								"area": map[string]any{"type": "string"},
								"kind": map[string]any{"type": "string", "enum": []string{"hard", "soft"}},
							},
						},
					},
					"resources": map[string]any{
						"type": "array",
						"items": map[string]any{
							"type":                 "object",
							"additionalProperties": false,
							"required":             []string{"title", "kind"},
							"properties": map[string]any{
								"title":           map[string]any{"type": "string"},
								"kind":            map[string]any{"type": "string", "enum": []string{"video", "reading", "practice"}},
								"url":             map[string]any{"type": "string"},
								"minutes":         map[string]any{"type": "integer"},
								"segment":         map[string]any{"type": "string"},
								"segment_minutes": map[string]any{"type": "integer"},
							},
						},
					},
				},
			},
		},
	},
}

func catalogUserPrompt(req CatalogRequest) string {
	var b strings.Builder
	if len(req.Areas) > 0 {
		b.WriteString("Existing areas:\n")
		for _, a := range req.Areas {
			fmt.Fprintf(&b, "- %s\n", a)
		}
	}
	if len(req.Existing) > 0 {
		b.WriteString("\nExisting concepts (area / concept):\n")
		for _, c := range req.Existing {
			fmt.Fprintf(&b, "- %s / %s\n", c.Area, c.Name)
		}
	}
	b.WriteString("\nText:\n<text>\n")
	b.WriteString(req.Text)
	b.WriteString("\n</text>\n")
	return b.String()
}

// parseCatalog decodes a reply that follows catalogSchema and drops what the
// API would reject (blank names, unknown kinds, non-positive durations), so
// the user gets a file that at least validates.
func parseCatalog(text string) (Catalog, error) {
	var out Catalog
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		return Catalog{}, fmt.Errorf("%w: invalid JSON: %w", ErrUnavailable, err)
	}
	concepts := out.Concepts[:0]
	for _, c := range out.Concepts {
		c.Area, c.Name, c.Description = strings.TrimSpace(c.Area), strings.TrimSpace(c.Name), strings.TrimSpace(c.Description)
		if c.Area == "" || c.Name == "" {
			continue
		}
		var reqs []CatalogPrereq
		for _, p := range c.Requires {
			p.Name, p.Area = strings.TrimSpace(p.Name), strings.TrimSpace(p.Area)
			self := strings.EqualFold(p.Name, c.Name) && (p.Area == "" || strings.EqualFold(p.Area, c.Area))
			if p.Name == "" || self {
				continue
			}
			if p.Kind != "hard" {
				p.Kind = "soft"
			}
			reqs = append(reqs, p)
		}
		c.Requires = reqs
		var res []CatalogResource
		for _, r := range c.Resources {
			r.Title, r.URL, r.Segment = strings.TrimSpace(r.Title), strings.TrimSpace(r.URL), strings.TrimSpace(r.Segment)
			if r.Title == "" || (r.Kind != "video" && r.Kind != "reading" && r.Kind != "practice") {
				continue
			}
			r.Minutes, r.SegmentMinutes = max(r.Minutes, 0), max(r.SegmentMinutes, 0)
			res = append(res, r)
		}
		c.Resources = res
		concepts = append(concepts, c)
	}
	out.Concepts = concepts
	return out, nil
}
