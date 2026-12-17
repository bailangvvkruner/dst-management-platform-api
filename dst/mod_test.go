package dst

import (
	"dst-management-platform-api/database/models"
	"testing"
)

func TestModIDFromConfigKey(t *testing.T) {
	tests := []struct {
		key  string
		id   int
		want bool
	}{
		{key: "client_mods_disabled", id: 0, want: true},
		{key: "workshop-3444078585", id: 3444078585, want: true},
		{key: "zz_hidden_tweaks", id: 0, want: false},
		{key: "zz_mem_tuner", id: 0, want: false},
		{key: "workshop-abc", id: 0, want: false},
		{key: "workshop-0", id: 0, want: false},
	}
	for _, tt := range tests {
		id, ok := modIDFromConfigKey(tt.key)
		if ok != tt.want || id != tt.id {
			t.Errorf("modIDFromConfigKey(%q) = (%d, %v), want (%d, %v)", tt.key, id, ok, tt.id, tt.want)
		}
	}
}

func TestGetEnabledModsIgnoresLocalMods(t *testing.T) {
	g := &Game{
		room: &models.Room{
			ModInOne: true,
			ModData: `return {
  ["workshop-123456"]={
    configuration_options={},
    enabled=true
  },
  ["zz_hidden_tweaks"]={
    configuration_options={},
    enabled=true
  },
  ["zz_mem_tuner"]={
    configuration_options={},
    enabled=true
  }
}`,
		},
		lang: "zh",
	}

	mods, err := g.getEnabledMods(0)
	if err != nil {
		t.Fatalf("getEnabledMods failed: %v", err)
	}
	if len(mods) != 1 || mods[0].ID != 123456 {
		t.Fatalf("expected only workshop mod 123456, got %#v", mods)
	}
}

func TestGetEnabledModsIncludesOnlyEnabledClientModsDisabled(t *testing.T) {
	g := &Game{
		room: &models.Room{
			ModInOne: true,
			ModData: `return {
  client_mods_disabled={
    configuration_options={},
    enabled=true
  },
  ["zz_hidden_tweaks"]={
    configuration_options={},
    enabled=true
  }
}`,
		},
		lang: "zh",
	}

	mods, err := g.getEnabledMods(0)
	if err != nil {
		t.Fatalf("getEnabledMods failed: %v", err)
	}
	if len(mods) != 1 || mods[0].ID != 0 {
		t.Fatalf("expected only client_mods_disabled(id 0), got %#v", mods)
	}
}

func TestGetEnabledModsSkipsDisabledClientModsDisabled(t *testing.T) {
	g := &Game{
		room: &models.Room{
			ModInOne: true,
			ModData: `return {
  client_mods_disabled={
    configuration_options={},
    enabled=false
  },
  ["workshop-123"]={
    configuration_options={},
    enabled=true
  }
}`,
		},
		lang: "zh",
	}

	mods, err := g.getEnabledMods(0)
	if err != nil {
		t.Fatalf("getEnabledMods failed: %v", err)
	}
	if len(mods) != 1 || mods[0].ID != 123 {
		t.Fatalf("expected only workshop mod 123, got %#v", mods)
	}
}
