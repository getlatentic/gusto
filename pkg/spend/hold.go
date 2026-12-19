package spend

import (
	"fmt"
	"time"
)

// Ask is a call about to leave, as the ledger needs it to decide whether it may.
type Ask struct {
	Credential string
	Model      string
	// Own says the call goes on a key the organization added for itself.
	Own bool
	// Most is the most the call can use: the request's every byte as an input token, which no tokenizer exceeds, and the
	// most output it can be given. A call that is let go holds what that costs until it is counted.
	Most Usage
	// Pictures is how many pictures the call sends, each held at what one costs on its model.
	Pictures int64
}

// DefaultPictureTokens is the most input tokens a picture is taken to cost on a model whose price does not say. It is
// above what most providers count for one picture, and an estimate.
const DefaultPictureTokens = 4_096

// Hold is what a call that was let go may cost, held against every cap it answers to until the call is counted, so calls
// that leave together cannot each find the same room under a cap. Release it once the call is counted, or did not leave.
type Hold struct {
	task     string
	usd      float64
	scopes   []monthly
	operator bool
	released bool
}

// heldOut says a cap was reached only by what calls in flight hold, not by what was spent, so a call it stops may wait.
func (r *Refusal) heldOut() bool { return r.InFlightUSD > 0 && !Reached(r.SpentUSD, r.LimitUSD) }

// inFlight is what calls that have left and are not yet counted may cost.
type inFlight struct {
	usd   float64
	calls int
}

func (f *inFlight) add(usd float64) {
	f.usd += usd
	f.calls++
}

// remove takes one call's hold away. The last one leaves exactly nothing, so no rounding is carried into the next.
func (f *inFlight) remove(usd float64) {
	f.calls--
	f.usd -= usd
	if f.calls == 0 {
		f.usd = 0
	}
}

// most is the most an ask can cost at this moment: no input read from a cache, each input token at the dearest rate the
// price has for input, and each picture at what the model counts for one.
func (p Price) most(ask Ask, sent time.Time) float64 {
	picture := int64(DefaultPictureTokens)
	if p.PictureTokens != nil {
		picture = *p.PictureTokens
	}
	input := ask.Most.Input + ask.Pictures*picture
	rate := max(p.InputPerMillion, orElse(p.CacheWritePerMillion, 0), orElse(p.CachedInputPerMillion, 0))
	perMillion := float64(input)*rate + float64(ask.Most.Output)*p.OutputPerMillion
	return perMillion / 1e6 * p.Peak.at(sent)
}

// hold takes what an ask may cost out of the room under every cap the task answers to. A model with no price holds
// nothing: a cap refuses it before this, and nothing else needs the figure.
func (l *Ledger) hold(task string, held *account, ask Ask) *Hold {
	price, _ := l.policy.price(ask.Credential, ask.Model)
	now := l.now()
	month := monthOf(now)
	taken := &Hold{task: task, usd: price.most(ask, now), operator: !ask.Own}
	taken.scopes = append(taken.scopes, monthly{scope: ByTeam, name: held.terms.Team, month: month})
	if held.terms.Allowance != "" {
		taken.scopes = append(taken.scopes, monthly{scope: ByAllowance, name: held.terms.Allowance, month: month})
	}
	if held.terms.Person != "" {
		taken.scopes = append(taken.scopes, monthly{scope: ByPerson, name: held.terms.Person, month: month})
	}
	if taken.operator {
		taken.scopes = append(taken.scopes, monthly{scope: ByPayer, name: PaidByOperator, month: month})
		l.operatorInFlight.add(taken.usd)
	}
	held.inFlight.add(taken.usd)
	for _, scope := range taken.scopes {
		l.inFlightOf(scope).add(taken.usd)
	}
	return taken
}

// Release gives back what a call held. Count the call first, so that for a moment it is held twice rather than not at
// all. Releasing a hold again, or a nil one, does nothing.
func (l *Ledger) Release(taken *Hold) {
	if taken == nil {
		return
	}
	l.guard.Lock()
	defer l.guard.Unlock()
	if taken.released {
		return
	}
	taken.released = true
	l.account(taken.task).inFlight.remove(taken.usd)
	for _, scope := range taken.scopes {
		flying := l.inFlightOf(scope)
		flying.remove(taken.usd)
		if flying.calls == 0 {
			delete(l.flying, scope)
		}
	}
	if taken.operator {
		l.operatorInFlight.remove(taken.usd)
	}
	close(l.released)
	l.released = make(chan struct{})
}

func (l *Ledger) inFlightOf(scope monthly) *inFlight {
	flying, found := l.flying[scope]
	if !found {
		flying = &inFlight{}
		l.flying[scope] = flying
	}
	return flying
}

// heldIn is what calls in flight under one scope this month may cost.
func (l *Ledger) heldIn(scope, name string) float64 {
	if flying, found := l.flying[monthly{scope: scope, name: name, month: monthOf(l.now())}]; found {
		return flying.usd
	}
	return 0
}

// stillRunning is what calls in flight may add to what a cap has spent, said after it, or nothing when none are.
func stillRunning(held float64) string {
	if held <= 0 {
		return ""
	}
	return fmt.Sprintf(", and calls still running may spend $%.4f more", held)
}
