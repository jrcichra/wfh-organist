package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadRestructures(t *testing.T) {
	dir := t.TempDir()
	yamlData := `
stops:
  - Swell:
      - name: "Bourdon 16'"
        code: "b0 63 00 b0 62 0b b0 06"
      - name: "Memory B"
  - Great:
      - name: "Principal 8'"
        code: "b1 63 00 b1 62 1f b1 06"
`
	if err := os.WriteFile(filepath.Join(dir, "stops.yaml"), []byte(yamlData), 0o644); err != nil {
		t.Fatal(err)
	}
	c := &Config{}
	c.Read(dir)
	if len(c.Stops) != 3 {
		t.Fatalf("got %d stops, want 3", len(c.Stops))
	}
	// groups keep the order they appear in the YAML file, not a
	// map-randomized one (the GUI shows stops in this order)
	if c.Stops[0].Group != "Swell" || c.Stops[1].Group != "Swell" || c.Stops[2].Group != "Great" {
		t.Errorf("group order = %s, %s, %s; want Swell, Swell, Great",
			c.Stops[0].Group, c.Stops[1].Group, c.Stops[2].Group)
	}
	// group order comes from the YAML file, so look stops up by name
	byName := map[string]Stop{}
	for _, s := range c.Stops {
		byName[s.Name] = s
	}
	bourdon, ok := byName["Bourdon 16'"]
	if !ok || bourdon.Group != "Swell" || bourdon.Code != "b0 63 00 b0 62 0b b0 06" {
		t.Errorf("Bourdon = %+v, want group Swell with its code", bourdon)
	}
	// a stop without a code (e.g. "Memory B") keeps an empty code
	memory, ok := byName["Memory B"]
	if !ok || memory.Group != "Swell" || memory.Code != "" {
		t.Errorf("Memory B = %+v, want group Swell and empty code", memory)
	}
}

// The bundled profiles must keep parsing: a bad stops.yaml panics the
// server at startup via common.Must.
func TestBundledProfilesParse(t *testing.T) {
	profiles := filepath.Join("..", "..", "..", "profiles")
	entries, err := os.ReadDir(profiles)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		c := &Config{}
		c.Read(filepath.Join(profiles, e.Name()))
		if len(c.Stops) == 0 {
			t.Errorf("profile %s has no stops", e.Name())
		}
		for _, s := range c.Stops {
			if s.Group == "" {
				t.Errorf("profile %s: stop %q has no group", e.Name(), s.Name)
			}
		}
	}
}
