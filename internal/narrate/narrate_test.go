package narrate

import (
	"strings"
	"testing"

	"github.com/GutoPin/kickoff.sh/internal/sim"
)

func TestEveryLanguageCoversTheSameEvents(t *testing.T) {
	for _, lang := range Langs {
		if len(lines[lang]) != len(lines["en"]) {
			t.Fatalf("%s covers %d events, en covers %d", lang, len(lines[lang]), len(lines["en"]))
		}
		for kind, set := range lines[lang] {
			for i := range set {
				l := Line(lang, kind, "Ember", i)
				if l == "" || strings.Contains(l, "%!") {
					t.Fatalf("%s %v #%d: bad line %q", lang, kind, i, l)
				}
			}
		}
	}
}

func TestQuietEventsAndUnknownLanguages(t *testing.T) {
	if l := Line("en", sim.Pass, "Ember", 0); l != "" {
		t.Fatalf("passes should not be narrated, got %q", l)
	}
	if l := Line("xx", sim.Goal, "Ember", 0); l != "" {
		t.Fatalf("unknown language should say nothing, got %q", l)
	}
}

func TestSystemLang(t *testing.T) {
	t.Setenv("LC_ALL", "")
	t.Setenv("LC_MESSAGES", "")
	t.Setenv("LANG", "es_PE.UTF-8")
	if got := SystemLang(); got != "es" {
		t.Fatalf("want es, got %s", got)
	}
	t.Setenv("LANG", "ja_JP.UTF-8")
	if got := SystemLang(); got != "en" {
		t.Fatalf("want en fallback, got %s", got)
	}
}
