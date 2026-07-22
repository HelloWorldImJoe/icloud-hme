package account

import (
	"testing"

	"icloud-hme/internal/hme"
)

func TestAliasMetaPersists(t *testing.T) {
	m, err := NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	acc, err := m.AddAccount("test", "", "icloud.com", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.UpdateAliasMeta(acc.ID, "Foo@icloud.com", true, true, " GitHub "); err != nil {
		t.Fatal(err)
	}

	reloaded, err := NewManager(m.dataDir)
	if err != nil {
		t.Fatal(err)
	}
	aliases := reloaded.ApplyAliasMeta(acc.ID, []hme.Alias{{Email: "foo@icloud.com"}})
	if len(aliases) != 1 || !aliases[0].Used || !aliases[0].IsPlus || aliases[0].Note != "GitHub" {
		t.Fatalf("meta not persisted: %+v", aliases)
	}
}
