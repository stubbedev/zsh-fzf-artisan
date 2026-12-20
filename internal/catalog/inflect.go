package catalog

import (
	"slices"
	"strings"

	"github.com/stubbedev/php-parser-go/token"
)

const (
	pluralS = "s"

	singularPerson = "person"
	pluralPerson   = "people"
	singularHuman  = "human"
	pluralHuman    = "humans"
	singularMan    = "man"
	pluralMan      = "men"
	singularChild  = "child"
	pluralChild    = "children"
	singularFoot   = "foot"
	pluralFoot     = "feet"
	singularTooth  = "tooth"
	pluralTooth    = "teeth"
	singularGoose  = "goose"
	pluralGoose    = "geese"
	singularMouse  = "mouse"
	pluralMouse    = "mice"
	singularQuiz   = "quiz"
	pluralQuiz     = "quizzes"
	singularMatrix = "matrix"
	pluralMatrix   = "matrices"
	singularVertex = "vertex"
	pluralVertex   = "vertices"
	singularIndex  = "index"
	pluralIndex    = "indices"
	singularX      = "x"
	pluralX        = "xes"
	singularCh     = "ch"
	pluralCh       = "ches"
	singularSs     = "ss"
	pluralSs       = "sses"
	singularSh     = "sh"
	pluralSh       = "shes"
	singularAy     = "ay"
	pluralAy       = "ays"
	singularEy     = "ey"
	pluralEy       = "eys"
	singularOy     = "oy"
	pluralOy       = "oys"
	singularUy     = "uy"
	pluralUy       = "uys"
	singularY      = "y"
	pluralY        = "ies"
	singularFfe    = "ffe"
	pluralFfe      = "ffes"
	singularFe     = "fe"
	pluralFe       = "ves"
	singularLf     = "lf"
	pluralLf       = "lves"
	singularRf     = "rf"
	pluralRf       = "rves"
	singularSis    = "sis"
	pluralSis      = "ses"
	singularTum    = "tum"
	pluralTum      = "ta"
	singularIum    = "ium"
	pluralIum      = "ia"
	singularUs     = "us"
	pluralUs       = "uses"

	uncountableAudio       = "audio"
	uncountableCattle      = "cattle"
	uncountableData        = "data"
	uncountableDeer        = "deer"
	uncountableEquipment   = "equipment"
	uncountableFeedback    = "feedback"
	uncountableFish        = "fish"
	uncountableHardware    = "hardware"
	uncountableInformation = "information"
	uncountableKin         = "kin"
	uncountableMetadata    = "metadata"
	uncountableMoney       = "money"
	uncountableNews        = "news"
	uncountablePolice      = "police"
	uncountableRecommended = "recommended"
	uncountableRelated     = "related"
	uncountableSeries      = "series"
	uncountableSheep       = "sheep"
	uncountableSoftware    = "software"
	uncountableSpecies     = "species"
	uncountableTraffic     = "traffic"
)

var (
	uncountables = []string{
		uncountableAudio, uncountableCattle, uncountableData, uncountableDeer, uncountableEquipment, uncountableFeedback,
		uncountableFish, uncountableHardware, uncountableInformation, uncountableKin, uncountableMetadata, uncountableMoney,
		uncountableNews, uncountablePolice, uncountableRecommended, uncountableRelated, uncountableSeries, uncountableSheep,
		uncountableSoftware, uncountableSpecies, uncountableTraffic,
	}
	pluralSuffixes = []struct{ singular, plural string }{
		{singularPerson, pluralPerson},
		{singularHuman, pluralHuman},
		{singularMan, pluralMan},
		{singularChild, pluralChild},
		{singularFoot, pluralFoot},
		{singularTooth, pluralTooth},
		{singularGoose, pluralGoose},
		{singularMouse, pluralMouse},
		{singularQuiz, pluralQuiz},
		{singularMatrix, pluralMatrix},
		{singularVertex, pluralVertex},
		{singularIndex, pluralIndex},
		{singularX, pluralX},
		{singularCh, pluralCh},
		{singularSs, pluralSs},
		{singularSh, pluralSh},
		{singularAy, pluralAy},
		{singularEy, pluralEy},
		{singularOy, pluralOy},
		{singularUy, pluralUy},
		{singularY, pluralY},
		{singularFfe, pluralFfe},
		{singularFe, pluralFe},
		{singularLf, pluralLf},
		{singularRf, pluralRf},
		{singularSis, pluralSis},
		{singularTum, pluralTum},
		{singularIum, pluralIum},
		{singularUs, pluralUs},
		{pluralS, pluralS},
	}
)

func tableOf(class string) string {
	snake := snakeCase(class)
	head, last := token.TextNone, snake
	if i := strings.LastIndexByte(snake, token.CharUnderscore); i >= 0 {
		head, last = snake[:i+1], snake[i+1:]
	}
	return head + plural(last)
}

func snakeCase(studly string) string {
	var b strings.Builder
	b.Grow(len(studly) + len(studly)/4)
	for i := range len(studly) {
		c := studly[i]
		if c >= token.CharUpperA && c <= token.CharUpperZ {
			if i > 0 {
				b.WriteByte(token.CharUnderscore)
			}
			c = token.LowerASCII(c)
		}
		b.WriteByte(c)
	}
	return b.String()
}

func plural(word string) string {
	if word == token.TextNone || slices.Contains(uncountables, word) {
		return word
	}
	for _, s := range pluralSuffixes {
		if stem, ok := strings.CutSuffix(word, s.singular); ok {
			return stem + s.plural
		}
	}
	return word + pluralS
}
