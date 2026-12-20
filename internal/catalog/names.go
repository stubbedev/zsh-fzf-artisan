package catalog

import (
	"github.com/stubbedev/phpkit/token"

	"github.com/stubbedev/zsh-fzf-artisan/internal/complete"
	"github.com/stubbedev/zsh-fzf-artisan/internal/project"
)

const (
	cmdMakePolicy   = "make:policy"
	cmdMakeFactory  = "make:factory"
	cmdMakeSeeder   = "make:seeder"
	cmdMakeObserver = "make:observer"
	cmdMakeResource = "make:resource"
	cmdMakeRequest  = "make:request"
	cmdMakeTest     = "make:test"
	cmdMakeJob      = "make:job"

	controllersDir = "app/Http/Controllers"
	policiesDir    = "app/Policies"
	factoriesDir   = "database/factories"
	observersDir   = "app/Observers"
	resourcesDir   = "app/Http/Resources"
	requestsDir    = "app/Http/Requests"
	jobsDir        = "app/Jobs"
	listenersDir   = "app/Listeners"

	suffixController   = "Controller"
	suffixPolicy       = "Policy"
	suffixFactory      = "Factory"
	suffixSeeder       = "Seeder"
	suffixObserver     = "Observer"
	suffixResource     = "Resource"
	suffixCollection   = "Collection"
	suffixRequest      = "Request"
	suffixTest         = "Test"
	suffixListener     = "Listener"
	suffixNotification = "Notification"
	prefixStore        = "Store"
	prefixUpdate       = "Update"
	prefixProcess      = "Process"
	prefixSend         = "Send"

	forModel = "for model "
	forEvent = "for event "
)

type nameBase struct {
	set   Set
	label string
}

type nameTemplate struct{ prefix, suffix string }

type nameSuggestion struct {
	command   string
	base      nameBase
	dir       string
	templates []nameTemplate
}

var (
	modelBase = nameBase{Models, forModel}
	eventBase = nameBase{Events, forEvent}

	nameSuggestions = [...]nameSuggestion{
		{cmdMakeCtrl, modelBase, controllersDir, []nameTemplate{{token.TextNone, suffixController}}},
		{cmdMakePolicy, modelBase, policiesDir, []nameTemplate{{token.TextNone, suffixPolicy}}},
		{cmdMakeFactory, modelBase, factoriesDir, []nameTemplate{{token.TextNone, suffixFactory}}},
		{cmdMakeSeeder, modelBase, project.SeedersDir, []nameTemplate{{token.TextNone, suffixSeeder}}},
		{cmdMakeObserver, modelBase, observersDir, []nameTemplate{{token.TextNone, suffixObserver}}},
		{cmdMakeResource, modelBase, resourcesDir, []nameTemplate{{token.TextNone, suffixResource}, {token.TextNone, suffixCollection}}},
		{cmdMakeRequest, modelBase, requestsDir, []nameTemplate{{prefixStore, suffixRequest}, {prefixUpdate, suffixRequest}}},
		{cmdMakeTest, modelBase, project.TestsDir, []nameTemplate{{token.TextNone, suffixTest}}},
		{cmdMakeJob, modelBase, jobsDir, []nameTemplate{{prefixProcess, token.TextNone}}},
		{cmdMakeListener, eventBase, listenersDir, []nameTemplate{{prefixSend, suffixNotification}, {token.TextNone, suffixListener}}},
	}
)

func suggestionSet(command string) (Set, bool) {
	for s := firstSuggestion; s < numSets; s++ {
		if s.suggestion().command == command {
			return s, true
		}
	}
	return 0, false
}

func (s Set) suggestion() nameSuggestion { return nameSuggestions[s-firstSuggestion] }

func (n nameSuggestion) suggest(in Inputs, bases []complete.Candidate) []complete.Candidate {
	if len(bases) == 0 {
		return nil
	}
	existing := classFiles(in.Walker, in.Project, n.dir)
	out := make([]complete.Candidate, 0, len(bases)*len(n.templates))
	for _, base := range bases {
		for _, t := range n.templates {
			name := t.prefix + base.Value + t.suffix
			if _, exists := existing[name]; !exists {
				out = append(out, complete.Candidate{Value: name, Description: n.base.label + base.Value})
			}
		}
	}
	return out
}
