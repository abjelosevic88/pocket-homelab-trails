package server

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	core "github.com/abjelosevic88/pocket-homelab-core/sdk"
	"github.com/abjelosevic88/pocket-homelab-trails/internal/store"
)

// The pocket:records contract (docs/records.md in pocket-homelab-core):
// Alice's demo data plus a few records that fill every listed field, Bob's
// own route and outing, and private text that must never leave the app.
// RECORDS_FIXTURE=<file> writes the answer (demo and test data only) for
// Pocket Insights' tests.
func TestRecordsContract(t *testing.T) {
	a := moveLinks(t)
	ctx := context.Background()
	alice, bob := a.ids["Alice"], a.ids["Bob"]
	if err := a.s.seedDemo(ctx, alice); err != nil {
		t.Fatal(err)
	}
	const secret = "PRIVATE-TEXT-7f3a"
	ele := 1500.0
	track := []store.Pt{{Lat: 43.81234, Lng: 18.45678, Ele: &ele}, {Lat: 43.82345, Lng: 18.46789, Ele: &ele}}
	rt := &store.Route{Name: "Old ridge path", Activity: "hike", Difficulty: "hard", Region: "Treskavica", StartName: "Trnovo", Description: secret + " route description",
		Tags: []string{"archived"}, Track: track, Archived: true, LinkURL: "https://example.com/route?token=" + secret}
	prepRoute(rt)
	if err := a.st.CreateRoute(ctx, alice, rt); err != nil {
		t.Fatal(err)
	}
	wp := &store.Waypoint{RouteID: rt.ID, Kind: "lake", Name: "Platno lake", Note: secret + " spot note", Lat: 43.61234, Lng: 18.38765, Ele: &ele, PlaceRef: "places:12"}
	if err := a.st.CreateWaypoint(ctx, alice, wp); err != nil {
		t.Fatal(err)
	}
	g := &store.Gear{Name: "Tent", Category: "shelter", WeightG: 1400, Note: secret + " gear note", InventoryRef: "inventory:9"}
	if err := a.st.CreateGear(ctx, alice, g); err != nil {
		t.Fatal(err)
	}
	o := &store.Outing{RouteID: &rt.ID, Title: "Treskavica weekend", Activity: "hike", Date: "2026-06-13", StartTime: "07:30", Status: store.OutingDone,
		People: []store.Person{{Name: "Test Friend", Email: "friend@example.com", Ref: "contacts:5"}}, Rating: 5, Notes: secret + " outing notes",
		Report: secret + " outing report", Conditions: secret + " conditions", ContactName: "Safety Person", ContactEmail: "safety@example.com",
		TripRef: "travel:3", TripName: "Mountains in June", CalRef: "calendar:44", HealthRef: "health:81", NoteRef: "notes:17",
		StartedAt: "2026-06-13T07:30:00Z", EndedAt: "2026-06-13T15:00:00Z"}
	if err := a.st.CreateOuting(ctx, alice, o); err != nil {
		t.Fatal(err)
	}
	brt := &store.Route{Name: "Bob's own ridge", Activity: "run", Track: track}
	prepRoute(brt)
	if err := a.st.CreateRoute(ctx, bob, brt); err != nil {
		t.Fatal(err)
	}
	if err := a.st.CreateOuting(ctx, bob, &store.Outing{RouteID: &brt.ID, Title: "Bob's outing", Activity: "run", Date: "2026-06-01", Status: store.OutingDone}); err != nil {
		t.Fatal(err)
	}

	code, body := a.raw("pcx_alice_records", "GET", core.RecordsPath, "", nil)
	if code != 200 {
		t.Fatalf("records → %d %s", code, body)
	}
	var got core.RecordList
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatal(err)
	}
	if got.Format != core.RecordsFormat || got.Meta["schema_version"] != "1" || !got.Filtered || got.Meta["app"] != "pocket-trails" {
		t.Fatalf("answer: %+v", got.Meta)
	}
	present := map[string]map[string]bool{}
	count := map[string]int{}
	for _, e := range got.Changes {
		if present[e.Kind] == nil {
			present[e.Kind] = map[string]bool{}
		}
		count[e.Kind]++
		for _, p := range core.RecordPaths(e.Record) {
			present[e.Kind][p] = true
		}
	}
	for kind, fields := range records.Contract() {
		for _, f := range fields {
			if !present[kind][f] {
				t.Errorf("%s: listed field %s is in no record", kind, f)
			}
		}
	}
	if count["route"] != len(demoRoutes)+1 || count["spot"] < 2 || count["gear"] < 2 || count["outing"] < 2 {
		t.Errorf("counts %v", count)
	}
	s := string(body)
	for _, bad := range []string{"Bob's own ridge", "Bob's outing", secret, "safety@example.com", "Safety Person", "contacts:5",
		"petrol station", "Lunch in Lukomir", `"track"`, `"preview"`, `"description"`, `"notes"`, `"report"`, `"weather"`, "43.81234", "43.61234"} {
		if strings.Contains(s, bad) {
			t.Errorf("the answer holds %q", bad)
		}
	}
	for _, want := range []string{`"start_lat":43.812`, `"lat":43.612`, "friend@example.com", "travel:3", "inventory:9", "places:12"} {
		if !strings.Contains(s, want) {
			t.Errorf("the answer lacks %s", want)
		}
	}

	// the link scopes: pocket:records reaches this route only; the export's
	// scope does not reach it
	for _, c := range []struct {
		tok, method, path string
		want              int
	}{
		{"pcx_alice_records", "GET", core.RecordsPath, 200},
		{"pcx_alice_records", "GET", "/api/v1/export.json", 403},
		{"pcx_alice_records", "GET", core.PortablePath, 403},
		{"pcx_alice_records", "GET", "/api/v1/routes", 403},
		{"pcx_alice_records", "GET", "/api/v1/pocket/search?q=a", 403},
		{"pcx_alice_records", "POST", core.RecordsPath, 405},
		{"pcx_alice_export", "GET", core.RecordsPath, 403},
		{"pcx_alice_read", "GET", core.RecordsPath, 403},
	} {
		if code, out := a.raw(c.tok, c.method, c.path, "", nil); code != c.want && !(c.want == 405 && code == 403) {
			t.Errorf("%s %s %s → %d, want %d (%s)", c.tok, c.method, c.path, code, c.want, out)
		}
	}

	// Bob sees only his own
	_, bb := a.raw("pcx_bob_records", "GET", core.RecordsPath, "", nil)
	if !strings.Contains(string(bb), "Bob's own ridge") || strings.Contains(string(bb), "Old ridge path") {
		t.Errorf("Bob's answer: %s", bb)
	}

	if f := os.Getenv("RECORDS_FIXTURE"); f != "" {
		var pretty map[string]any
		_ = json.Unmarshal(body, &pretty)
		out, _ := json.MarshalIndent(pretty, "", " ")
		if err := os.WriteFile(f, append(out, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
