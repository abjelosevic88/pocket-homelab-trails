package server

import (
	"math"
	"net/http"
	"strconv"

	core "github.com/abjelosevic88/pocket-homelab-core/sdk"
	"github.com/abjelosevic88/pocket-homelab-trails/internal/store"
)

// records is what a reader that only analyses (Pocket Insights) may read,
// under its own link scope pocket:records (docs/records.md in
// pocket-homelab-core): every route, outing, spot and piece of gear of the
// person, cut down to the fields listed here. Never a track or its preview
// line, a description, notes, the report or conditions, the safety contact
// or the weather; positions are rounded to 3 decimals (about 100 m).
//
// records (no server) is the contract: link scopes, the offer, the fields.
// The route is served by newRecords(s).
var records = newRecords(nil)

func newRecords(s *Server) *core.Records {
	return &core.Records{
		Schema: "1",
		Meta: func(r *http.Request) (map[string]any, error) {
			return map[string]any{"app": "pocket-trails", "version": Version, "distance_unit": "m", "height_unit": "m"}, nil
		},
		Kinds: []core.RecordKind{
			{Kind: "route", Fields: []string{"id", "name", "activity", "level", "region", "tags[]", "distance_m", "gain_m", "loss_m",
				"min_ele", "max_ele", "minutes", "loop", "start_name", "start_lat", "start_lng", "end_lat", "end_lng",
				"favourite", "archived", "outings_done", "last_done", "created_at", "updated_at"}, List: s.listRouteRecords},
			{Kind: "outing", Fields: []string{"id", "route_id", "route_name", "title", "activity", "date", "start_time", "status", "rating",
				"distance_m", "gain_m", "minutes", "start_lat", "start_lng", "people[].name", "people[].email",
				"trip_ref", "trip_name", "cal_ref", "health_ref", "note_ref", "created_at", "updated_at"}, List: s.listOutingRecords},
			{Kind: "spot", Fields: []string{"id", "route_id", "route_name", "kind", "name", "lat", "lng", "ele", "place_ref", "created_at"}, List: s.listSpotRecords},
			{Kind: "gear", Fields: []string{"id", "name", "category", "weight_g", "worn", "consumable", "archived", "inventory_ref", "packs", "created_at"}, List: s.listGearRecords},
		},
	}
}

func round3(v float64) float64 { return math.Round(v*1000) / 1000 }

func round3p(p *float64) *float64 {
	if p == nil {
		return nil
	}
	v := round3(*p)
	return &v
}

func round1p(p *float64) *float64 {
	if p == nil {
		return nil
	}
	v := math.Round(*p*10) / 10
	return &v
}

func recID(id int64) string { return strconv.FormatInt(id, 10) }

func (s *Server) allRoutes(r *http.Request) ([]*store.Route, error) {
	var out []*store.Route
	for _, arch := range []bool{false, true} {
		list, err := s.store.ListRoutes(r.Context(), actorID(r.Context()), store.RouteFilter{Archived: arch})
		if err != nil {
			return nil, err
		}
		out = append(out, list...)
	}
	return out, nil
}

func (s *Server) listRouteRecords(r *http.Request) (map[string]any, error) {
	routes, err := s.allRoutes(r)
	if err != nil {
		return nil, err
	}
	pace := s.settingsOf(r.Context(), actorID(r.Context())).PacePct
	out := map[string]any{}
	for _, rt := range routes {
		decorateRoute(rt, pace)
		out[recID(rt.ID)] = map[string]any{"id": rt.ID, "name": rt.Name, "activity": rt.Activity, "level": rt.Level, "region": rt.Region,
			"tags": rt.Tags, "distance_m": math.Round(rt.DistanceM), "gain_m": math.Round(rt.GainM), "loss_m": math.Round(rt.LossM),
			"min_ele": round1p(rt.MinEle), "max_ele": round1p(rt.MaxEle), "minutes": rt.Minutes, "loop": rt.Loop, "start_name": rt.StartName,
			"start_lat": round3p(rt.StartLat), "start_lng": round3p(rt.StartLng), "end_lat": round3p(rt.EndLat), "end_lng": round3p(rt.EndLng),
			"favourite": rt.Favourite, "archived": rt.Archived, "outings_done": rt.Done, "last_done": rt.LastDone,
			"created_at": rt.CreatedAt, "updated_at": rt.UpdatedAt}
	}
	return out, nil
}

func (s *Server) listOutingRecords(r *http.Request) (map[string]any, error) {
	uid := actorID(r.Context())
	outs, facts, err := s.store.ListOutings(r.Context(), uid, store.OutingFilter{})
	if err != nil {
		return nil, err
	}
	pace := s.settingsOf(r.Context(), uid).PacePct
	out := map[string]any{}
	for i, o := range outs {
		decorateOuting(o, facts[i], pace)
		dist, gain, minutes := walked(o)
		people := make([]map[string]any, 0, len(o.People))
		for _, p := range o.People {
			people = append(people, map[string]any{"name": p.Name, "email": p.Email})
		}
		out[recID(o.ID)] = map[string]any{"id": o.ID, "route_id": o.RouteID, "route_name": o.RouteName, "title": o.Title, "activity": o.Activity,
			"date": o.Date, "start_time": o.StartTime, "status": o.Status, "rating": o.Rating,
			"distance_m": math.Round(dist), "gain_m": math.Round(gain), "minutes": minutes,
			"start_lat": round3p(o.StartLat), "start_lng": round3p(o.StartLng), "people": people,
			"trip_ref": o.TripRef, "trip_name": o.TripName, "cal_ref": o.CalRef, "health_ref": o.HealthRef, "note_ref": o.NoteRef,
			"created_at": o.CreatedAt, "updated_at": o.UpdatedAt}
	}
	return out, nil
}

func (s *Server) listSpotRecords(r *http.Request) (map[string]any, error) {
	routes, err := s.allRoutes(r)
	if err != nil {
		return nil, err
	}
	names := map[int64]string{}
	for _, rt := range routes {
		names[rt.ID] = rt.Name
	}
	wps, err := s.store.AllWaypoints(r.Context(), actorID(r.Context()))
	if err != nil {
		return nil, err
	}
	out := map[string]any{}
	for _, w := range wps {
		out[recID(w.ID)] = map[string]any{"id": w.ID, "route_id": w.RouteID, "route_name": names[w.RouteID], "kind": w.Kind, "name": w.Name,
			"lat": round3(w.Lat), "lng": round3(w.Lng), "ele": round1p(w.Ele), "place_ref": w.PlaceRef, "created_at": w.CreatedAt}
	}
	return out, nil
}

func (s *Server) listGearRecords(r *http.Request) (map[string]any, error) {
	out := map[string]any{}
	for _, arch := range []bool{false, true} {
		list, err := s.store.ListGear(r.Context(), actorID(r.Context()), arch, "")
		if err != nil {
			return nil, err
		}
		for _, g := range list {
			out[recID(g.ID)] = map[string]any{"id": g.ID, "name": g.Name, "category": g.Category, "weight_g": g.WeightG, "worn": g.Worn,
				"consumable": g.Consumable, "archived": g.Archived, "inventory_ref": g.InventoryRef, "packs": g.Packs, "created_at": g.CreatedAt}
		}
	}
	return out, nil
}
