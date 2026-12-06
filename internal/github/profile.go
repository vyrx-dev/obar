package github

import (
	"context"
	"encoding/json"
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
	// maxProfilePages bounds the followers and repositories GraphQL pagination
	// at five 100-item pages.
	maxProfilePages = 5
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
	for page := 0; page < maxProfilePages; page++ {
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

// starsQuery asks every owned non-fork repository for its newest stargazers in
// one nested GraphQL read. The REST stargazer endpoint returns page 1 in an
// arbitrary old order (the source of the @Wilnux Apr 14 row), so it is not used.
const starsQuery = `query($cursor: String) {
  viewer {
    repositories(first: 100, after: $cursor, ownerAffiliations: OWNER, isFork: false, orderBy: {field: PUSHED_AT, direction: DESC}) {
      nodes {
        nameWithOwner
        stargazerCount
        stargazers(first: 10, orderBy: {field: STARRED_AT, direction: DESC}) {
          edges { starredAt node { login } }
        }
      }
      pageInfo { hasNextPage endCursor }
    }
  }
}`

type starsPayload struct {
	Data struct {
		Viewer struct {
			Repositories struct {
				Nodes []struct {
					NameWithOwner  string `json:"nameWithOwner"`
					StargazerCount int    `json:"stargazerCount"`
					Stargazers     struct {
						Edges []struct {
							StarredAt time.Time `json:"starredAt"`
							Node      struct {
								Login string `json:"login"`
							} `json:"node"`
						} `json:"edges"`
					} `json:"stargazers"`
				} `json:"nodes"`
				PageInfo struct {
					HasNextPage bool   `json:"hasNextPage"`
					EndCursor   string `json:"endCursor"`
				} `json:"pageInfo"`
			} `json:"repositories"`
		} `json:"viewer"`
	} `json:"data"`
	Errors []json.RawMessage `json:"errors"`
}

// Stars reads the newest stargazers across every owned non-fork repository,
// merged by starredAt descending at the activity layer. The live result shows
// Privetee/VrajVyas47/jeremylowery rather than REST page 1's old @Wilnux row.
func (c *Client) Stars(ctx context.Context) ([]Star, error) {
	ctx, cancel := context.WithTimeout(ctx, profileTimeout)
	defer cancel()

	stars := make([]Star, 0)
	cursor := ""
	for page := 0; page < maxProfilePages; page++ {
		args := []string{"api", "-i", "graphql", "-f", "query=" + starsQuery}
		if cursor != "" {
			args = append(args, "-f", "cursor="+cursor)
		}
		response, err := c.call(ctx, profileTimeout, args...)
		if err != nil {
			return nil, err
		}
		payload, err := decodeStars(response.Body)
		if err != nil {
			return nil, err
		}
		for _, repo := range payload.Data.Viewer.Repositories.Nodes {
			if repo.StargazerCount <= 0 || !validRepoName(repo.NameWithOwner) {
				continue
			}
			star := Star{Repo: repo.NameWithOwner, Total: repo.StargazerCount}
			for _, edge := range repo.Stargazers.Edges {
				if edge.Node.Login == "" || edge.StarredAt.IsZero() {
					continue
				}
				star.Recent = append(star.Recent, StarEvent{Login: edge.Node.Login, StarredAt: edge.StarredAt})
			}
			sort.SliceStable(star.Recent, func(i, j int) bool {
				return star.Recent[i].StarredAt.After(star.Recent[j].StarredAt)
			})
			if len(star.Recent) > 0 {
				stars = append(stars, star)
			}
		}
		if !payload.Data.Viewer.Repositories.PageInfo.HasNextPage ||
			payload.Data.Viewer.Repositories.PageInfo.EndCursor == "" {
			break
		}
		cursor = payload.Data.Viewer.Repositories.PageInfo.EndCursor
	}
	return stars, nil
}

func decodeStars(body []byte) (starsPayload, error) {
	var payload starsPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		return starsPayload{}, Failure{Kind: KindDecode}
	}
	if len(payload.Errors) > 0 {
		return starsPayload{}, Failure{Kind: KindOther}
	}
	return payload, nil
}
