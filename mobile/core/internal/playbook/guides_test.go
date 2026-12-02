package playbook

import (
	"strings"
	"testing"
)

func TestGuides(t *testing.T) {
	if len(Workflows) != 7 || len(Recovery) != 5 {
		t.Fatal("missing offline guides")
	}
	for _, g := range Workflows {
		if len(g.Steps) < 3 || g.Name == "" {
			t.Fatal(g.Name)
		}
		for _, s := range g.Steps {
			if len(s.Text) == 0 {
				t.Fatal("empty step")
			}
		}
	}
	for i, g := range Recovery {
		if len(g.Steps) < 3 || i < 3 && !strings.HasPrefix(g.Support, "https://") {
			t.Fatal(g.Name)
		}
	}
}
