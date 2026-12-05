package github

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"time"
)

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

const (
	// maxStarredRepos bounds the per-open stargazer reads to three repositories.
	maxStarredRepos = 3
	// maxFollowerPages is the 5 x 100 cap for the followers list. The REST
	// endpoint has no recency order, so this is only a deterministic identity
	// set for baseline/new-event detection.
	maxFollowerPages = 5
	// starPageSize keeps the recent stargazer reads small but deep enough to
	// sort a real recent window.
	starPageSize = 20
)

// followersQuery asks the GraphQL viewer connection, whose node order is the
// same newest-first order as the web recent-followers page. The public REST
// followers endpoint has no follow timestamp and a different order.
const followersQuery = `query($cursor: String) {
  viewer {
    followers(first: 100, after: $cursor) {
      totalCount
      nodes { login }
      pageInfo { hasNextPage endCursor }
    }
  }
}`

type followersPayload struct {
	Data struct {
		Viewer struct {
			Followers struct {
				TotalCount int `json:"totalCount"`
				Nodes      []struct {
					Login string `json:"login"`
				} `json:"nodes"`
				PageInfo struct {
					HasNextPage bool   `json:"hasNextPage"`
					EndCursor   string `json:"endCursor"`
				} `json:"pageInfo"`
			} `json:"followers"`
		} `json:"viewer"`
	} `json:"data"`
	Errors []json.RawMessage `json:"errors"`
}

// Followers reads the follower total and up to five 100-item pages through
// GraphQL. The node order matches the web recent list, so unlike the REST
// endpoint these logins are genuinely recent; GitHub still exposes no exact
// follow timestamp.
func (c *Client) Followers(ctx context.Context) (Followers, error) {
	ctx, cancel := context.WithTimeout(ctx, profileTimeout)
	defer cancel()

	followers := Followers{}
	cursor := ""
	for page := 0; page < maxFollowerPages; page++ {
		args := []string{"api", "-i", "graphql", "-f", "query=" + followersQuery}
		if cursor != "" {
			args = append(args, "-f", "cursor="+cursor)
		}
		response, err := c.call(ctx, profileTimeout, args...)
		if err != nil {
			return followers, err
		}
		payload, err := decodeFollowers(response.Body)
		if err != nil {
			return followers, err
		}
		if page == 0 {
			followers.Total = payload.Data.Viewer.Followers.TotalCount
		}
		for _, node := range payload.Data.Viewer.Followers.Nodes {
			if node.Login != "" {
				followers.Logins = append(followers.Logins, node.Login)
			}
		}
		if !payload.Data.Viewer.Followers.PageInfo.HasNextPage ||
			payload.Data.Viewer.Followers.PageInfo.EndCursor == "" {
			break
		}
		cursor = payload.Data.Viewer.Followers.PageInfo.EndCursor
	}
	return followers, nil
}

func decodeFollowers(body []byte) (followersPayload, error) {
	var payload followersPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		return followersPayload{}, Failure{Kind: KindDecode}
	}
	if len(payload.Errors) > 0 {
		return followersPayload{}, Failure{Kind: KindOther}
	}
	return payload, nil
}

// Stars reads the user's repositories, keeps the three with the most stars and
// their recent stargazers. The stargazer request asks for the star+json media
// type so each event carries starred_at, then sorts by that timestamp
// descending. A failing stargazer read leaves that repo's total in place.
func (c *Client) Stars(ctx context.Context) ([]Star, error) {
	ctx, cancel := context.WithTimeout(ctx, profileTimeout)
	defer cancel()

	response, err := c.call(ctx, profileTimeout, getArgs("user/repos?per_page=100&sort=pushed")...)
	if err != nil {
		return nil, err
	}
	var repos []struct {
		FullName        string `json:"full_name"`
		StargazersCount int    `json:"stargazers_count"`
	}
	if err := json.Unmarshal(response.Body, &repos); err != nil {
		return nil, Failure{Kind: KindDecode}
	}

	sort.SliceStable(repos, func(i, j int) bool {
		if repos[i].StargazersCount == repos[j].StargazersCount {
			return repos[i].FullName < repos[j].FullName
		}
		return repos[i].StargazersCount > repos[j].StargazersCount
	})

	stars := make([]Star, 0, maxStarredRepos)
	for _, repo := range repos {
		if len(stars) == maxStarredRepos {
			break
		}
		if repo.StargazersCount <= 0 || !validRepoName(repo.FullName) {
			continue
		}
		star := Star{Repo: repo.FullName, Total: repo.StargazersCount}
		args := []string{
			"api", "-i", "--method", "GET",
			"-H", "Accept: application/vnd.github.star+json",
			fmt.Sprintf("repos/%s/stargazers?per_page=%d", repo.FullName, starPageSize),
		}
		if response, err := c.call(ctx, profileTimeout, args...); err == nil {
			var users []struct {
				User struct {
					Login string `json:"login"`
				} `json:"user"`
				Login     string    `json:"login"`
				StarredAt time.Time `json:"starred_at"`
			}
			if json.Unmarshal(response.Body, &users) == nil {
				for _, entry := range users {
					login := entry.User.Login
					if login == "" {
						login = entry.Login
					}
					if login == "" || entry.StarredAt.IsZero() {
						continue
					}
					star.Recent = append(star.Recent, StarEvent{Login: login, StarredAt: entry.StarredAt})
				}
				sort.SliceStable(star.Recent, func(i, j int) bool {
					return star.Recent[i].StarredAt.After(star.Recent[j].StarredAt)
				})
				seen := make(map[string]bool, len(star.Recent))
				deduped := star.Recent[:0]
				for _, event := range star.Recent {
					if seen[event.Login] {
						continue
					}
					seen[event.Login] = true
					deduped = append(deduped, event)
				}
				star.Recent = deduped
			}
		}
		stars = append(stars, star)
	}
	return stars, nil
}
