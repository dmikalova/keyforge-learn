package groups

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	kfgroups "github.com/dmikalova/keyforge-data/groups"
)

const testFile = `{
  "updated": "2026-12-04",
  "groups": [
    {"id": "b-seattle", "name": "B Club", "kind": "club", "country": "United States",
     "region": "Washington", "city": "Seattle", "lat": 47.6, "lng": -122.3,
     "source": {"name": "Test"}, "checked": "2026-12-04"},
    {"id": "a-seattle", "name": "A Store", "kind": "store", "country": "United States",
     "region": "Washington", "city": "Seattle",
     "source": {"name": "Test"}, "checked": "2026-12-04"},
    {"id": "us-wide", "name": "US Wide", "kind": "club", "country": "United States",
     "source": {"name": "Test"}, "checked": "2026-12-04"},
    {"id": "c-berlin", "name": "C Club", "kind": "club", "country": "Germany",
     "city": "Berlin", "source": {"name": "Test"}, "checked": "2026-12-04"},
    {"id": "online", "name": "Online Group", "kind": "online",
     "links": {"discord": "https://discord.gg/example"},
     "source": {"name": "Test"}, "checked": "2026-12-04"}
  ]
}`

func TestNewDirectory(t *testing.T) {
	f, err := kfgroups.Parse([]byte(testFile))
	if err != nil {
		t.Fatal(err)
	}

	d := NewDirectory(f)

	if d.Count != 5 || d.Updated != "2026-12-04" {
		t.Errorf("count %d, updated %q", d.Count, d.Updated)
	}

	if len(d.Countries) != 2 || d.Countries[0].Name != "United States" ||
		d.Countries[0].ID != "united-states" || d.Countries[0].Count != 3 {
		t.Fatalf("countries = %+v", d.Countries)
	}

	us := d.Countries[0].Regions
	if len(us) != 2 || us[0].Name != "" || us[1].Name != "Washington" {
		t.Fatalf("the regions of the United States = %+v", us)
	}

	if g := us[1].Groups; g[0].Name != "A Store" || g[1].Name != "B Club" {
		t.Errorf("the groups of Washington are not by name: %s, %s", g[0].Name, g[1].Name)
	}

	if len(d.Online) != 1 || d.Online[0].ID != "online" {
		t.Errorf("online = %+v", d.Online)
	}
}

func TestLoaderKeepsTheLastGoodList(t *testing.T) {
	path := filepath.Join(t.TempDir(), "groups.json")
	if err := os.WriteFile(path, []byte(testFile), 0o600); err != nil {
		t.Fatal(err)
	}

	l := NewLoader(path, nil)
	if l.Current() != nil {
		t.Fatal("a new loader has a list")
	}

	if err := l.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(path, []byte(`{"groups": [{"id": ""}]}`), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := l.Refresh(context.Background()); err == nil {
		t.Error("a bad file loads")
	}

	if d := l.Current(); d == nil || d.Count != 5 {
		t.Errorf("the loader did not keep the last good list: %+v", d)
	}
}
