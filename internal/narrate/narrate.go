// package narrate turns match events into a line of commentary.
package narrate

import (
	"fmt"
	"os"
	"strings"

	"github.com/GutoPin/kickoff.sh/internal/sim"
)

var Langs = []string{"en", "es", "pt"}

// %s is the team the event belongs to
var lines = map[string]map[sim.EventKind][]string{
	"en": {
		sim.Kickoff: {"%s get us under way", "%s kick off", "here we go, %s on the ball"},
		sim.Goal:    {"GOAL! %s score!", "it's in! %s!", "GOAL for %s!", "what a finish from %s!"},
		sim.Save:    {"great save by the %s keeper", "the %s keeper says no", "kept out by %s"},
		sim.Post:    {"off the post!", "the woodwork saves them!", "so close for %s!"},
		sim.Tackle:  {"%s win it back", "clean tackle from %s", "%s take the ball away"},
		sim.Whistle: {"full time!", "that's the final whistle"},
	},
	"es": {
		sim.Kickoff: {"mueve %s", "saca %s del centro", "arranca %s"},
		sim.Goal:    {"¡GOOOL de %s!", "¡adentro! ¡gol de %s!", "¡GOL! ¡lo grita %s!", "¡golazo de %s!"},
		sim.Save:    {"¡qué atajada del arquero de %s!", "el arquero de %s dice que no", "tapa %s"},
		sim.Post:    {"¡al palo!", "¡el poste los salva!", "¡casi para %s!"},
		sim.Tackle:  {"recupera %s", "barrida limpia de %s", "%s se queda con la pelota"},
		sim.Whistle: {"¡final del partido!", "pita el árbitro, se acabó"},
	},
	"pt": {
		sim.Kickoff: {"sai jogando %s", "%s dá o pontapé inicial", "começa %s"},
		sim.Goal:    {"GOOOL de %s!", "tá lá dentro! gol de %s!", "GOL! é de %s!", "golaço de %s!"},
		sim.Save:    {"que defesa do goleiro de %s!", "o goleiro de %s diz não", "defende %s"},
		sim.Post:    {"na trave!", "a trave salva!", "quase para %s!"},
		sim.Tackle:  {"%s recupera a bola", "carrinho limpo de %s", "%s fica com a bola"},
		sim.Whistle: {"fim de jogo!", "apita o árbitro, acabou"},
	},
}

// line is the commentary for an event, or "" when it isn't worth a word.
// pick chooses between the variants.
func Line(lang string, kind sim.EventKind, team string, pick int) string {
	set := lines[lang][kind]
	if len(set) == 0 {
		return ""
	}
	l := set[pick%len(set)]
	if strings.Contains(l, "%s") {
		return fmt.Sprintf(l, team)
	}
	return l
}

// systemlang guesses the language from the environment, english if unsure.
func SystemLang() string {
	for _, k := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := os.Getenv(k); len(v) >= 2 {
			if _, ok := lines[v[:2]]; ok {
				return v[:2]
			}
			return "en"
		}
	}
	return "en"
}
