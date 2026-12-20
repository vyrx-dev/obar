package github

import "time"

// Followers is the profile's follower total and the logins returned by the
// REST followers endpoint in its own deterministic order. The public REST
// endpoint exposes no follow timestamp and its order is not the same as the
// web "recent followers" list, so the card does not call this recency.
type Followers struct {
	Total  int
	Logins []string
}

// StarEvent is one recent stargazer with the only timestamp GitHub gives us.
type StarEvent struct {
	Login     string
	StarredAt time.Time
}

// Star is one repository's stargazer total and its recent events.
type Star struct {
	Repo   string
	Total  int
	Recent []StarEvent
}
