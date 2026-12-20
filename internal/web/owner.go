package web

import (
	"net/http"
	"slices"
	"strings"

	"github.com/getlatentic/gusto/internal/team"

	"github.com/getlatentic/gusto/internal/compare"
	"github.com/getlatentic/gusto/internal/instance"
	"github.com/getlatentic/gusto/internal/tasks"
)

// sharedSignIn is who the shared password signs somebody in as. It is the
// operator's own sign-in, so it is an admin, and what it made belongs to no
// one person.
const sharedSignIn = "the shared sign-in"

// UseAdmins names the people who see everybody's work as well as their own.
func (s *Server) UseAdmins(emails []string) {
	s.admins = map[string]bool{}
	for _, email := range emails {
		s.admins[strings.ToLower(strings.TrimSpace(email))] = true
	}
}

// roleFor is the role a person the provider vouched for signs in with, or that
// they are refused. An address named in GUSTO_ADMINS is an admin whatever their
// groups say, so the operator cannot lock themselves out by mapping groups.
func (s *Server) roleFor(who Person) (Role, bool) {
	if s.admins[strings.ToLower(strings.TrimSpace(who.Email))] {
		return Admin, true
	}
	return s.identity.access.roleOf(who)
}

// admin is whether an admin asked. A request made with a person's token is never an admin's, whatever else it carries.
func (s *Server) admin(r *http.Request) bool { return personOf(r) == "" && s.keeper.role(r) == Admin }

// askerName is who is asking: the person a token acts as, or whoever the session says.
func (s *Server) askerName(r *http.Request) string {
	if person := personOf(r); person != "" {
		return person
	}
	return s.keeper.who(r)
}

// mayUse says whether the person asking may see what owner made. Work with no
// owner, and work the shared sign-in made, has no person to belong to, so only
// an admin sees it. On a server with no identity provider the shared sign-in is
// the owner, and a computer that owner approved sees what the owner made.
func (s *Server) mayUse(r *http.Request, owner string) bool {
	if s.admin(r) {
		return true
	}
	return s.isOwner(r, owner)
}

// isOwner says whether the person asking is the owner, an admin or not.
func (s *Server) isOwner(r *http.Request, owner string) bool {
	return owner != "" && (owner != sharedSignIn || s.soleOwner()) && strings.EqualFold(owner, s.askerName(r))
}

// yourInstances is the agents the person asking made, an admin's too: not everybody's, which ownInstances lists for an admin.
func (s *Server) yourInstances(r *http.Request) []instance.Instance {
	return slices.DeleteFunc(s.ownInstances(r, s.instances.List()), func(each instance.Instance) bool { return !s.isOwner(r, each.Who) })
}

// owned is the instance the path names when the person asking may use it: its owner, in its team.
func (s *Server) owned(r *http.Request) (instance.Instance, bool) {
	held, found := s.instances.Get(r.PathValue("id"))
	if !found || !s.inTeam(r, held.Team) || !s.mayChange(r, held) {
		return instance.Instance{}, false
	}
	return held, true
}

// mayChange says whether the person asking may change the instance itself: its owner, and of a room, an owner who is still one of its
// admins. A founder an admin took out of the room, or made a member of it, has no say over it, though they made it.
func (s *Server) mayChange(r *http.Request, held instance.Instance) bool {
	if s.admin(r) {
		return true
	}
	if held.Room && len(held.Members) > 0 && held.RoleOf(s.askerName(r)) != instance.RoleAdmin {
		return false
	}
	return s.mayUse(r, held.Who)
}

// shared is the instance the path names when the person asking owns it or is in it as a room, in its team: what they
// may read, say something in, and keep files in. Changing the instance itself stays with its owner.
func (s *Server) shared(r *http.Request) (instance.Instance, bool) {
	held, found := s.instances.Get(r.PathValue("id"))
	if !found || !s.inTeam(r, held.Team) || !s.mayRead(r, held) {
		return instance.Instance{}, false
	}
	return held, true
}

// mayRead says whether the person asking may read what is in the instance: its owner, and of a room, anybody in it, but not an owner
// who is no longer in it.
func (s *Server) mayRead(r *http.Request, held instance.Instance) bool {
	if held.Room && len(held.Members) > 0 {
		return s.admin(r) || s.inRoom(r, held)
	}
	return s.mayUse(r, held.Who) || s.inRoom(r, held)
}

func (s *Server) sharedOr404(w http.ResponseWriter, r *http.Request) (instance.Instance, bool) {
	held, found := s.shared(r)
	if !found {
		http.NotFound(w, r)
	}
	return held, found
}

// inRoom says whether the person asking is in a room.
func (s *Server) inRoom(r *http.Request, held instance.Instance) bool {
	return held.Room && held.RoleOf(s.askerName(r)) != ""
}

// mayUseRecord says whether the person asking may see a task: their own, or a turn in a room they are in, in a team
// they are in.
func (s *Server) mayUseRecord(r *http.Request, record tasks.Record) bool {
	if !s.inTeam(r, record.Team) {
		return false
	}
	if s.mayUse(r, record.Asked) {
		return true
	}
	held, found := s.instances.Get(record.Instance)
	return found && s.inRoom(r, held)
}

// mine is owned that answers 404 itself. Somebody else's agent gets the answer a
// missing one does, so a guess cannot tell the two apart.
func (s *Server) mine(w http.ResponseWriter, r *http.Request) (instance.Instance, bool) {
	held, found := s.owned(r)
	if !found {
		http.NotFound(w, r)
	}
	return held, found
}

// ownProject is mine for the person's own agents: a room is spoken in on its own pages, with its members and their agents, so it is
// not found here.
func (s *Server) ownProject(w http.ResponseWriter, r *http.Request) (instance.Instance, bool) {
	held, found := s.mine(w, r)
	if found && held.Room {
		http.NotFound(w, r)
		return instance.Instance{}, false
	}
	return held, found
}

func (s *Server) ownInstances(r *http.Request, all []instance.Instance) []instance.Instance {
	var kept []instance.Instance
	here := s.teamOf(r)
	for _, each := range all {
		// A room is listed among rooms, not among a person's own projects.
		if !each.Room && team.Same(each.Team, here) && s.mayUse(r, each.Who) {
			kept = append(kept, each)
		}
	}
	return kept
}

func (s *Server) ownTasks(r *http.Request, all []tasks.Record) []tasks.Record {
	var kept []tasks.Record
	here := s.teamOf(r)
	for _, each := range all {
		if team.Same(each.Team, here) && s.mayUse(r, each.Asked) {
			kept = append(kept, each)
		}
	}
	return kept
}

func (s *Server) ownLineups(r *http.Request, all []compare.Lineup) []compare.Lineup {
	var kept []compare.Lineup
	here := s.teamOf(r)
	for _, each := range all {
		if team.Same(each.Team, here) && s.mayUse(r, each.Who) {
			kept = append(kept, each)
		}
	}
	return kept
}
