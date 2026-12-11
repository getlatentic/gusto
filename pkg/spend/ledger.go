package spend

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"time"
)

// Tally is what a task, or a team in a month, has spent.
type Tally struct {
	Calls int `json:"calls"`
	// USD is the sum of every call whose cost is known. It is a floor, not a
	// total, whenever Unmeasured is above zero.
	USD        float64 `json:"usd"`
	Unmeasured int     `json:"unmeasured"`
	// Uncounted is the calls whose answer said nothing of what they used, so
	// their tokens are missing from the counts below as well as their cost.
	Uncounted    int   `json:"uncounted"`
	InputTokens  int64 `json:"inputTokens"`
	CachedTokens int64 `json:"cachedTokens"`
	OutputTokens int64 `json:"outputTokens"`
	// Refused is the calls a cap kept from leaving. They cost nothing and are
	// not in Calls.
	Refused int `json:"refused"`
}

func (t *Tally) add(call Call) {
	if call.Refused != nil {
		t.Refused++
		return
	}
	t.Calls++
	if call.Counted() {
		t.InputTokens += valueOf(call.InputTokens)
		t.CachedTokens += valueOf(call.CachedTokens)
		t.OutputTokens += valueOf(call.OutputTokens)
	} else if call.billed() {
		t.Uncounted++
	}
	switch {
	case call.Measured():
		t.USD += *call.USD
	case call.billed() || call.Counted():
		t.Unmeasured++
	}
}

func valueOf(count *int64) int64 {
	if count == nil {
		return 0
	}
	return *count
}

// Terms are what a task was allowed when it started: the team it counts
// against, the project it is reported under, and the cap in its own budget. A
// nil cap is no cap; a zero cap allows nothing.
type Terms struct {
	Team    string
	Project string
	Harness string
	CapUSD  *float64
	// Allowance names what a room's agent spends in its room, counted by the month across its turns, and AllowanceUSD is the
	// most it may spend there in one.
	Allowance    string
	AllowanceUSD *float64
	// Person is who asked for the task, whose monthly budget the ledger reads at each call; see UsePersonBudgets.
	Person string
}

// Reached says what has been spent has come to a limit, so nothing more may leave. Every cap, budget and allowance is reached
// by the same rule.
func Reached(spent, limit float64) bool { return spent >= limit }

// account is one task's terms and what it has spent against them. Blind counts
// the answers the provider accepted and the proxy could not price, which is
// money a cap has no way to see.
type account struct {
	terms    Terms
	tally    Tally
	blind    int
	inFlight inFlight
}

// Scopes a call is counted under, each by the month it happened in. A day is
// counted as a scope of its own, named by its date, so a month's report can
// say how the spending fell across it.
const (
	ByTask    = "job"
	ByProject = "project"
	ByTeam    = "team"
	ByHarness = "harness"
	ByModel   = "model"
	ByDay     = "day"
	// ByAllowance is a room's agent in its room, as "<room>/<agent>".
	ByAllowance = "allowance"
	// ByPerson is who asked for a task.
	ByPerson = "person"
	// ByPayer is who paid the provider: the operator, for the operator's keys, or the organization, for a key it added.
	ByPayer = "payer"
)

// Payers a call is counted under.
const (
	PaidByOperator     = "operator"
	PaidByOrganization = "organization"
)

// payerOf is who paid the provider for a call.
func payerOf(call Call) string {
	if call.Own {
		return PaidByOrganization
	}
	return PaidByOperator
}

// monthly names one tally: a task, a project or a team, in one calendar month.
type monthly struct {
	scope string
	name  string
	month string
}

// Ledger holds what every task, project and team spent in each month, and
// decides whether the next call may leave. A team's cap and the report read
// the same tallies, so they cannot disagree. The proxy is its only writer while
// a server runs; Rebuild reads the same lines back from disk at start.
type Ledger struct {
	guard  sync.Mutex
	policy Policy
	tasks  map[string]*account
	months map[monthly]*Tally
	now    func() time.Time
	// operatorEver is everything counted on the operator's keys, in any month, which a credit is held to.
	operatorEver float64
	credit       *credit
	// flying is what calls in flight may cost under each scope they are held in, and operatorInFlight is the part on the
	// operator's keys, which the credit is held to; see Hold.
	flying           map[monthly]*inFlight
	operatorInFlight inFlight
	// released is closed, and made again, each time a hold is given back, to wake the calls waiting for room.
	released chan struct{}
	// budgets is what each person may spend in a calendar month, all their tasks together; see UsePersonBudgets.
	budgets atomic.Pointer[func(person string) (float64, bool)]
}

func NewLedger(policy Policy) *Ledger {
	return &Ledger{
		policy:   policy,
		tasks:    map[string]*account{},
		months:   map[monthly]*Tally{},
		flying:   map[monthly]*inFlight{},
		released: make(chan struct{}),
		now:      time.Now,
	}
}

// Policy is the prices and team caps this ledger counts with.
func (l *Ledger) Policy() Policy {
	l.guard.Lock()
	defer l.guard.Unlock()
	return l.policy
}

// SetPolicy changes the prices and the caps, from the next call on. What has been counted is kept: a cap that is lowered below
// what a team has spent refuses its next call, and one that is raised allows more.
func (l *Ledger) SetPolicy(policy Policy) {
	l.guard.Lock()
	defer l.guard.Unlock()
	l.policy = policy
}

// SetPrices changes what the ledger prices a model at, from the next call on. Calls it has counted keep
// the cost they were written with. The map is kept, not copied, so it is not written to afterwards.
func (l *Ledger) SetPrices(prices map[string]Price) {
	l.guard.Lock()
	defer l.guard.Unlock()
	l.policy.Prices = prices
}

// Begin records a task's terms. A task run again keeps what it already spent,
// because its record still holds those calls.
func (l *Ledger) Begin(task string, terms Terms) {
	l.guard.Lock()
	defer l.guard.Unlock()
	l.account(task).terms = terms
}

// UsePersonBudgets says what each person may spend in a month, and false for a person with no budget. It is asked at each
// call, so a budget an admin lowers holds from the next call of a task already running. It may read a file, so it is asked
// before the ledger's lock is taken.
func (l *Ledger) UsePersonBudgets(budget func(person string) (float64, bool)) {
	l.budgets.Store(&budget)
}

// personBudget is the budget of the person who asked for a task, read before the ledger's lock is taken.
type personBudget struct {
	limit float64
	set   bool
}

func (l *Ledger) personBudgetOf(task string) personBudget {
	budget := l.budgets.Load()
	if budget == nil {
		return personBudget{}
	}
	l.guard.Lock()
	person := l.account(task).terms.Person
	l.guard.Unlock()
	if person == "" {
		return personBudget{}
	}
	limit, set := (*budget)(person)
	return personBudget{limit: limit, set: set}
}

// Allow is asked before a call leaves. A call it lets go comes with the hold it takes under every cap, which is released
// once the call is counted; a refusal names the cap that stops it. A cap is reached by what was spent and what calls in
// flight may yet spend, so calls sent at once take it past its limit by one call's most at worst. A call that only the
// calls in flight keep out waits for one of them to be counted and is asked again, until ctx ends: what they hold is the
// most they can cost, and the room they leave is often enough.
func (l *Ledger) Allow(ctx context.Context, task string, ask Ask) (*Hold, *Refusal) {
	for {
		hold, refusal, counted := l.allowNow(task, ask)
		if refusal == nil || counted == nil {
			return hold, refusal
		}
		select {
		case <-counted:
		case <-ctx.Done():
			return nil, refusal
		}
	}
}

// allowNow is one asking. A refusal that only calls in flight cause comes with what closes when one of them is released.
func (l *Ledger) allowNow(task string, ask Ask) (*Hold, *Refusal, <-chan struct{}) {
	credit := l.creditLimit()
	person := l.personBudgetOf(task)
	l.guard.Lock()
	defer l.guard.Unlock()
	held := l.account(task)
	refusal := l.capReached(held, person, ask.Own, credit)
	if refusal != nil && !refusal.heldOut() {
		return nil, refusal, nil
	}
	// A request that names no model, such as a list of the models, costs nothing, so what others hold is no reason to wait.
	if ask.Model == "" {
		refusal = nil
	}
	if uncounted := l.uncountable(held, person, ask.Credential, ask.Model, ask.Own, credit); uncounted != nil {
		return nil, uncounted, nil
	}
	if refusal != nil {
		return nil, refusal, l.released
	}
	return l.hold(task, held, ask), nil, nil
}

// capReached is the cap that stops a call, or nil: the first a task answers to whose spending has reached it, else the
// first that only calls in flight take there. A call on the organization's own key answers to neither the operator's
// cap nor the credit.
func (l *Ledger) capReached(held *account, person personBudget, own bool, credit creditNow) *Refusal {
	reached := []*Refusal{l.taskSpent(held), l.teamSpent(held), l.allowanceSpent(held), l.personSpent(held, person)}
	if !own {
		reached = append(reached, l.organizationSpent(), l.creditSpent(credit))
	}
	var heldOut *Refusal
	for _, refusal := range reached {
		switch {
		case refusal == nil:
		case !refusal.heldOut():
			return refusal
		case heldOut == nil:
			heldOut = refusal
		}
	}
	return heldOut
}

// Count adds a call that happened, or was refused, to the task, its project
// and its team, in the month it happened.
func (l *Ledger) Count(task string, call Call) {
	if !call.ToModel() {
		return
	}
	l.guard.Lock()
	l.countLocked(task, call)
	credited := l.credit != nil && !call.Own && call.USD != nil && *call.USD > 0
	used := 0.0
	if credited {
		used = l.creditUsedLocked()
	}
	l.guard.Unlock()
	if credited {
		l.keepCreditUsed(used)
	}
}

func (l *Ledger) countLocked(task string, call Call) {
	if !call.Own && call.USD != nil {
		l.operatorEver += *call.USD
	}
	held := l.account(task)
	held.tally.add(call)
	if call.Refused == nil && call.billed() && !call.Measured() {
		held.blind++
	}
	sent := time.Unix(call.AtUnix, 0).UTC()
	month := monthOf(sent)
	for scope, name := range map[string]string{
		ByTask: task, ByProject: held.terms.Project, ByTeam: held.terms.Team,
		ByHarness: held.terms.Harness, ByModel: call.Named(), ByDay: sent.Format("2006-01-02"), ByAllowance: held.terms.Allowance,
		ByPayer: payerOf(call), ByPerson: held.terms.Person,
	} {
		if (scope == ByAllowance || scope == ByPerson) && name == "" {
			continue
		}
		l.tally(scope, name, month).add(call)
	}
}

func (l *Ledger) account(task string) *account {
	held, found := l.tasks[task]
	if !found {
		held = &account{}
		l.tasks[task] = held
	}
	return held
}

func (l *Ledger) tally(scope, name, month string) *Tally {
	key := monthly{scope: scope, name: name, month: month}
	tally, found := l.months[key]
	if !found {
		tally = &Tally{}
		l.months[key] = tally
	}
	return tally
}

func monthOf(at time.Time) string { return at.UTC().Format("2006-01") }

func (l *Ledger) taskSpent(held *account) *Refusal {
	limit, flying := held.terms.CapUSD, held.inFlight.usd
	if limit == nil || !Reached(held.tally.USD+flying, *limit) {
		return nil
	}
	return &Refusal{
		Cap: "job", LimitUSD: *limit, SpentUSD: held.tally.USD, InFlightUSD: flying,
		Reason: fmt.Sprintf("this task has spent $%.4f of its $%.4f cap", held.tally.USD, *limit) + stillRunning(flying),
	}
}

func (l *Ledger) teamSpent(held *account) *Refusal {
	limit, capped := l.policy.teamCap(held.terms.Team)
	if !capped {
		return nil
	}
	month := monthOf(l.now())
	spent, flying := l.tally(ByTeam, held.terms.Team, month).USD, l.heldIn(ByTeam, held.terms.Team)
	if !Reached(spent+flying, limit) {
		return nil
	}
	return &Refusal{
		Cap: "team", Team: held.terms.Team, LimitUSD: limit, SpentUSD: spent, InFlightUSD: flying,
		Reason: fmt.Sprintf("team %s has spent $%.4f of its $%.4f cap for %s", held.terms.Team, spent, limit, month) + stillRunning(flying),
	}
}

func (l *Ledger) allowanceSpent(held *account) *Refusal {
	limit := held.terms.AllowanceUSD
	if limit == nil || held.terms.Allowance == "" {
		return nil
	}
	month := monthOf(l.now())
	spent, flying := l.tally(ByAllowance, held.terms.Allowance, month).USD, l.heldIn(ByAllowance, held.terms.Allowance)
	if !Reached(spent+flying, *limit) {
		return nil
	}
	return &Refusal{
		Cap: "allowance", LimitUSD: *limit, SpentUSD: spent, InFlightUSD: flying,
		Reason: fmt.Sprintf("this agent has spent $%.4f of its $%.4f allowance in this room for %s", spent, *limit, month) + stillRunning(flying),
	}
}

// personSpent refuses a call once the person who asked for the task has spent their month's budget.
func (l *Ledger) personSpent(held *account, budget personBudget) *Refusal {
	if !budget.set {
		return nil
	}
	month := monthOf(l.now())
	spent, flying := l.tally(ByPerson, held.terms.Person, month).USD, l.heldIn(ByPerson, held.terms.Person)
	if !Reached(spent+flying, budget.limit) {
		return nil
	}
	return &Refusal{
		Cap: "person", LimitUSD: budget.limit, SpentUSD: spent, InFlightUSD: flying,
		Reason: fmt.Sprintf("%s has spent $%.2f of their $%.2f budget for %s", held.terms.Person, spent, budget.limit, month) +
			stillRunning(flying) + "; an admin of the organization can raise it",
	}
}

// SpentThisMonth is what one scope's name has spent in the current month, such as an agent in its room under ByAllowance.
func (l *Ledger) SpentThisMonth(scope, name string) float64 {
	l.guard.Lock()
	defer l.guard.Unlock()
	if tally, found := l.months[monthly{scope: scope, name: name, month: monthOf(l.now())}]; found {
		return tally.USD
	}
	return 0
}

// organizationSpent is what every task has spent this month on the operator's keys, against the operator's cap on the whole
// server. It is the payer's tally, which the report shows beside the organization's own.
func (l *Ledger) organizationSpent() *Refusal {
	limit, capped := l.policy.OrganizationCap()
	if !capped {
		return nil
	}
	month := monthOf(l.now())
	spent, flying := l.tally(ByPayer, PaidByOperator, month).USD, l.heldIn(ByPayer, PaidByOperator)
	if !Reached(spent+flying, limit) {
		return nil
	}
	return &Refusal{
		Cap: "organisation", LimitUSD: limit, SpentUSD: spent, InFlightUSD: flying,
		Reason: fmt.Sprintf("this organization has spent $%.4f of its $%.4f cap for %s", spent, limit, month) + stillRunning(flying),
	}
}

// uncountable refuses a call a cap could not count. A cap that cannot see
// what is spent is not holding anything, so it fails closed: before the call
// when the model has no price, and after an answer that carried no usage.
func (l *Ledger) uncountable(held *account, person personBudget, credential, model string, own bool, credit creditNow) *Refusal {
	governing, found := l.governing(held, person, own, credit)
	if !found {
		return nil
	}
	switch {
	case model != "" && !l.policy.Priced(credential, model):
		governing.Reason = fmt.Sprintf("%s has no price in the spend policy, so the %s cap cannot count it", model, governing.Cap)
	case held.blind > 0:
		governing.Reason = fmt.Sprintf("an answer to this task carried no usage, so the %s cap cannot count what it spends", governing.Cap)
	default:
		return nil
	}
	return governing
}

// governing is the cap this task answers to: the task's own, its team's, its agent's allowance in the room, the budget of the
// person who asked, and the operator's on the organization and the credit last, which a call on the organization's own key does
// not answer to.
func (l *Ledger) governing(held *account, person personBudget, own bool, credit creditNow) (*Refusal, bool) {
	month := monthOf(l.now())
	if limit := held.terms.CapUSD; limit != nil {
		return &Refusal{Cap: "job", LimitUSD: *limit, SpentUSD: held.tally.USD}, true
	}
	if limit, capped := l.policy.teamCap(held.terms.Team); capped {
		spent := l.tally(ByTeam, held.terms.Team, month).USD
		return &Refusal{Cap: "team", Team: held.terms.Team, LimitUSD: limit, SpentUSD: spent}, true
	}
	if limit := held.terms.AllowanceUSD; limit != nil && held.terms.Allowance != "" {
		spent := l.tally(ByAllowance, held.terms.Allowance, month).USD
		return &Refusal{Cap: "allowance", LimitUSD: *limit, SpentUSD: spent}, true
	}
	if person.set {
		spent := l.tally(ByPerson, held.terms.Person, month).USD
		return &Refusal{Cap: "person", LimitUSD: person.limit, SpentUSD: spent}, true
	}
	if limit, capped := l.policy.OrganizationCap(); capped && !own {
		return &Refusal{Cap: "organisation", LimitUSD: limit}, true
	}
	if credit.held && l.credit != nil && !own {
		return &Refusal{Cap: "credit", LimitUSD: credit.limit, SpentUSD: l.creditUsedLocked()}, true
	}
	return nil, false
}
