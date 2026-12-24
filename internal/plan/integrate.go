package plan

// Relation describes local HEAD and the remote branch after fetching.
type Relation struct {
	LocalUnborn  bool // local branch has no commit yet
	RemoteExists bool // remote branch exists
	Same         bool // local and remote point to the same commit
	LocalBehind  bool // local is an ancestor of remote (strictly behind)
	LocalAhead   bool // remote is an ancestor of local (strictly ahead)

	// Remote-tracking ref before this fetch, and whether it is an ancestor of the
	// new remote ref. If not, the remote history was rewritten (invariant I6).
	HadOldRemote        bool
	OldRemoteIsAncestor bool
}

// Action is what the sync pass does to integrate local and remote.
type Action int

const (
	ActNothing     Action = iota // in sync
	ActPush                      // only local commits: push
	ActFastForward               // only remote commits: fast-forward local
	ActMerge                     // both: merge, then push
	ActHalt                      // remote history rewritten: stop (I6)
)

func (a Action) String() string {
	return [...]string{"nothing", "push", "fast-forward", "merge", "halt"}[a]
}

// DecideIntegration chooses the integration action. Pure function (L7).
func DecideIntegration(r Relation) Action {
	if r.HadOldRemote && r.RemoteExists && !r.OldRemoteIsAncestor {
		return ActHalt
	}
	if r.HadOldRemote && !r.RemoteExists {
		return ActHalt // remote branch vanished
	}
	switch {
	case !r.RemoteExists && r.LocalUnborn:
		return ActNothing
	case !r.RemoteExists:
		return ActPush
	case r.LocalUnborn:
		return ActFastForward
	case r.Same:
		return ActNothing
	case r.LocalBehind:
		return ActFastForward
	case r.LocalAhead:
		return ActPush
	default:
		return ActMerge
	}
}
