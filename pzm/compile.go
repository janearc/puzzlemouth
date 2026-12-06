package pzm

import (
	"fmt"
	"slices"
	"sync"
)

// compiled holds immutable declaration indexes. Handlers and parsed values
// belong to the invocation and are never kept here.
type compiled struct {
	checked             bool
	once                sync.Once
	optionTables        sync.Map // selected verb name to immutable map[string]Flag
	verbPages           sync.Map // verb name to rendered page, filled on demand
	err                 error
	verbs               map[string]int
	meanings            map[string]meaning
	legacy              map[string]bool
	hasCompatibility    bool
	toolHelp, agentHelp func() string
}

// invalidatePlan discards indexes built before the latest declaration.
func (tool *Tool) invalidatePlan() {
	if tool.plan != nil && tool.plan.checked {
		tool.plan = new(compiled)
	}
}

// compile validates declarations before publishing dispatch indexes and lazy help pages.
func (tool *Tool) compile() {
	plan := tool.plan
	plan.checked = true
	plan.err = tool.validate()
	if plan.err != nil {
		return
	}
	plan.verbs = make(map[string]int)
	plan.meanings = map[string]meaning{}
	plan.legacy = map[string]bool{}
	for _, key := range []string{"-h", "--help", "--agent-help", "--help-claude"} {
		plan.meanings[key] = meaning{whose: parsers}
	}
	for i, declared := range tool.allVerbs() {
		plan.registerVerb(i, declared)
	}
	for _, flag := range slices.Concat(tool.flags, presentationFlags) {
		selector := meaning{whose: toolsOwn, long: flag.declared.Long(), takes: flag.kind != switchKind, optional: flag.optional}
		plan.meanings[selector.long] = selector
		if short := flag.declared.Short(); short != "" {
			plan.meanings[short] = selector
		}
		if flag.legacy {
			plan.meanings["-"+flag.declared.Name()] = selector
		}
		plan.legacy[flag.declared.Name()] = flag.legacy
		plan.hasCompatibility = plan.hasCompatibility || flag.legacy || flag.optional
	}
	plan.toolHelp = sync.OnceValue(tool.renderToolHelp)
	plan.agentHelp = sync.OnceValue(tool.renderAgentHelp)
}

// Check validates the tool and reuses its result until the declarations change.
func (tool *Tool) Check() error {
	if tool.plan == nil {
		return fmt.Errorf("declare the tool with pzm.New")
	}
	tool.plan.once.Do(tool.compile)
	return tool.plan.err
}

// registerVerb indexes a verb selector and the options accepted before it.
func (plan *compiled) registerVerb(i int, declared declaredVerb) {
	name := declared.verb.Name()
	plan.verbs[name] = i
	selector := meaning{whose: asksVerb, verb: name}
	plan.meanings[declared.verb.Long()] = selector
	if short := declared.verb.Short(); short != "" {
		plan.meanings[short] = selector
	}
	for _, flag := range declared.allFlags() {
		plan.registerOption(name, flag)
	}
}

// registerOption records shared spellings and diagnoses incompatible declarations.
func (plan *compiled) registerOption(owner string, flag Flag) {
	keys := []string{flag.declared.Long(), flag.declared.Short()}
	if flag.legacy {
		keys = append(keys, "-"+flag.declared.Name())
	}
	for _, key := range keys {
		if key == "" {
			continue
		}
		old := plan.meanings[key]
		takes := flag.kind != switchKind
		if old.whose == verbsOwn && (old.differs(flag, takes) || old.optional != flag.optional) {
			old.err = disagreement(key)
		}
		old.whose, old.long, old.takes, old.optional = verbsOwn, flag.declared.Long(), takes, flag.optional
		old.owners = append(old.owners, owner)
		plan.meanings[key] = old
	}
	plan.legacy[flag.declared.Name()] = plan.legacy[flag.declared.Name()] || flag.legacy
	plan.hasCompatibility = plan.hasCompatibility || flag.legacy || flag.optional
}
