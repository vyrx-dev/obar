package github

import (
	"context"
	"encoding/json"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

// WorkItem is one pull request or issue the card can show as recent activity.
// Repo and URL are validated before the value reaches this struct, and URL is
// always a strict https://github.com page or empty.
type WorkItem struct {
	Kind      string // "PullRequest" or "Issue"
	Repo      string
	Number    int
	Title     string
	State     string // "OPEN", "MERGED", "CLOSED"
	IsDraft   bool
	Author    string
	UpdatedAt time.Time
	URL       string
}

// ActivitySnapshot is the single GraphQL read that seeds the Activity tab: the
// viewer, its recent followers, the newest stargazers across owned repos and
// the recent pull-request/issue work involving the viewer. The Has fields
// distinguish a genuinely empty section from one the server omitted during a
// partial response, so a missing section never overwrites cached card state.
type ActivitySnapshot struct {
	Login        string
	Followers    Followers
	Stars        []Star
	WorkItems    []WorkItem
	HasFollowers bool
	HasStars     bool
	HasWorkItems bool
	PartialErr   error
}

// activityQuery fetches the whole Activity tab in one GraphQL request. The
// starred repositories are ordered by stargazer count so a zero-star repo ends
// that branch, while recentRepos is ordered by push time for current work.
const activityQuery = `query {
  viewer {
    login
    followers(first: 15) {
      totalCount
      nodes { login }
    }
    starredRepos: repositories(first: 50, ownerAffiliations: OWNER, isFork: false, orderBy: {field: STARGAZERS, direction: DESC}) {
      nodes {
        nameWithOwner
        stargazerCount
        stargazers(first: 5, orderBy: {field: STARRED_AT, direction: DESC}) {
          edges { starredAt node { login } }
        }
      }
    }
    recentRepos: repositories(first: 20, ownerAffiliations: OWNER, isFork: false, orderBy: {field: PUSHED_AT, direction: DESC}) {
      nodes {
        nameWithOwner
        pullRequests(first: 3, states: [OPEN, MERGED], orderBy: {field: UPDATED_AT, direction: DESC}) {
          nodes { number title state isDraft updatedAt url author { login } }
        }
        issues(first: 3, states: [OPEN], orderBy: {field: UPDATED_AT, direction: DESC}) {
          nodes { number title state updatedAt url author { login } }
        }
      }
    }
  }
  involved: search(query: "involves:@me sort:updated-desc", type: ISSUE, first: 12) {
    nodes {
      __typename
      ... on PullRequest { number title state isDraft updatedAt url author { login } repository { nameWithOwner } }
      ... on Issue { number title state updatedAt url author { login } repository { nameWithOwner } }
    }
  }
}`

type wireWorkNode struct {
	Typename  string    `json:"__typename"`
	Number    int       `json:"number"`
	Title     string    `json:"title"`
	State     string    `json:"state"`
	IsDraft   bool      `json:"isDraft"`
	UpdatedAt time.Time `json:"updatedAt"`
	URL       string    `json:"url"`
	Author    struct {
		Login string `json:"login"`
	} `json:"author"`
	Repository struct {
		NameWithOwner string `json:"nameWithOwner"`
	} `json:"repository"`
}

type wireStarredRepo struct {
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
}

type wireWorkRepo struct {
	NameWithOwner string `json:"nameWithOwner"`
	PullRequests  struct {
		Nodes []wireWorkNode `json:"nodes"`
	} `json:"pullRequests"`
	Issues struct {
		Nodes []wireWorkNode `json:"nodes"`
	} `json:"issues"`
}

// wireGraphQLError keeps only the machine-readable type and path. Messages and
// bodies are deliberately discarded so nothing sensitive can reach the card or
// log.
type wireGraphQLError struct {
	Type string `json:"type"`
	Path []any  `json:"path"`
}

type activityPayload struct {
	Data *struct {
		Viewer *struct {
			Login     string `json:"login"`
			Followers *struct {
				TotalCount int `json:"totalCount"`
				Nodes      []struct {
					Login string `json:"login"`
				} `json:"nodes"`
			} `json:"followers"`
			StarredRepos *struct {
				Nodes []wireStarredRepo `json:"nodes"`
			} `json:"starredRepos"`
			RecentRepos *struct {
				Nodes []wireWorkRepo `json:"nodes"`
			} `json:"recentRepos"`
		} `json:"viewer"`
		Involved *struct {
			Nodes []wireWorkNode `json:"nodes"`
		} `json:"involved"`
	} `json:"data"`
	Errors []wireGraphQLError `json:"errors"`
}

// Activity reads followers, stars, pull requests and issues in one GraphQL
// query. A partial field-level failure still returns the usable sections with
// their Has flags cleared for the missing ones; a null viewer or a rate-limit
// error is a hard failure.
func (c *Client) Activity(ctx context.Context) (ActivitySnapshot, error) {
	ctx, cancel := context.WithTimeout(ctx, profileTimeout)
	defer cancel()

	response, err := c.call(ctx, profileTimeout, "api", "-i", "graphql", "-f", "query="+activityQuery)
	if err != nil {
		return ActivitySnapshot{}, err
	}
	return decodeActivity(response.Body, response.Header)
}

func decodeActivity(body []byte, header http.Header) (ActivitySnapshot, error) {
	var payload activityPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		return ActivitySnapshot{}, Failure{Kind: KindDecode}
	}

	fatal, partial := classifyActivityErrors(payload.Errors, header)
	if fatal != nil {
		return ActivitySnapshot{}, fatal
	}
	if payload.Data == nil || payload.Data.Viewer == nil {
		if partial != nil {
			return ActivitySnapshot{}, partial
		}
		return ActivitySnapshot{}, Failure{Kind: KindDecode}
	}

	viewer := payload.Data.Viewer
	if !safeSegment(viewer.Login) {
		return ActivitySnapshot{}, Failure{Kind: KindDecode}
	}
	snapshot := ActivitySnapshot{Login: viewer.Login, PartialErr: partial}
	failedFollowers, failedStars, failedRecent, failedInvolved := activityErrorSections(payload.Errors)

	if viewer.Followers != nil && !failedFollowers {
		snapshot.HasFollowers = true
		snapshot.Followers.Total = viewer.Followers.TotalCount
		for _, node := range viewer.Followers.Nodes {
			if safeSegment(node.Login) {
				snapshot.Followers.Logins = append(snapshot.Followers.Logins, node.Login)
			}
		}
	}

	if viewer.StarredRepos != nil && !failedStars {
		snapshot.HasStars = true
		for _, repo := range viewer.StarredRepos.Nodes {
			if repo.StargazerCount <= 0 || !validRepoName(repo.NameWithOwner) {
				continue
			}
			star := Star{Repo: repo.NameWithOwner, Total: repo.StargazerCount}
			for _, edge := range repo.Stargazers.Edges {
				if !safeSegment(edge.Node.Login) || edge.StarredAt.IsZero() {
					continue
				}
				star.Recent = append(star.Recent, StarEvent{Login: edge.Node.Login, StarredAt: edge.StarredAt})
			}
			sort.SliceStable(star.Recent, func(i, j int) bool {
				return star.Recent[i].StarredAt.After(star.Recent[j].StarredAt)
			})
			if len(star.Recent) > 0 {
				snapshot.Stars = append(snapshot.Stars, star)
			}
		}
	}

	items := make([]WorkItem, 0)
	if viewer.RecentRepos != nil && !failedRecent {
		snapshot.HasWorkItems = true
		for _, repo := range viewer.RecentRepos.Nodes {
			for _, node := range repo.PullRequests.Nodes {
				node.Typename = "PullRequest"
				node.Repository.NameWithOwner = repo.NameWithOwner
				items = append(items, workItemFromWire(node))
			}
			for _, node := range repo.Issues.Nodes {
				node.Typename = "Issue"
				node.Repository.NameWithOwner = repo.NameWithOwner
				items = append(items, workItemFromWire(node))
			}
		}
	}
	if payload.Data.Involved != nil && !failedInvolved {
		snapshot.HasWorkItems = true
		for _, node := range payload.Data.Involved.Nodes {
			items = append(items, workItemFromWire(node))
		}
	}
	snapshot.WorkItems = dedupeWorkItems(items)

	if !snapshot.HasFollowers && !snapshot.HasStars && !snapshot.HasWorkItems {
		if snapshot.PartialErr != nil {
			return ActivitySnapshot{}, snapshot.PartialErr
		}
		return ActivitySnapshot{}, Failure{Kind: KindDecode}
	}
	return snapshot, nil
}

func classifyActivityErrors(errors []wireGraphQLError, header http.Header) (fatal, partial error) {
	for _, entry := range errors {
		kind := graphQLErrorKind(entry.Type)
		failure := Failure{Kind: kind}
		if kind == KindRateLimit {
			failure.Reset = parseRateLimitReset(header)
			return failure, nil
		}
		if kind == KindAuth {
			return failure, nil
		}
		if partial == nil {
			partial = failure
		}
	}
	return nil, partial
}

// activityErrorSections maps GraphQL error paths onto the response sections
// they touched. A section with any field-level error is treated as unavailable
// rather than authoritative, so its cached card state survives.
func activityErrorSections(errors []wireGraphQLError) (followers, stars, recent, involved bool) {
	for _, entry := range errors {
		if len(entry.Path) == 0 {
			continue
		}
		first, _ := entry.Path[0].(string)
		switch first {
		case "viewer":
			if len(entry.Path) < 2 {
				followers, stars, recent = true, true, true
				continue
			}
			second, _ := entry.Path[1].(string)
			switch second {
			case "followers":
				followers = true
			case "starredRepos", "repositories":
				stars = true
			case "recentRepos":
				recent = true
			}
		case "involved", "search":
			involved = true
		}
	}
	return followers, stars, recent, involved
}

func graphQLErrorKind(errType string) FailureKind {
	switch strings.ToUpper(strings.TrimSpace(errType)) {
	case "RATE_LIMITED":
		return KindRateLimit
	case "UNAUTHORIZED":
		return KindAuth
	case "FORBIDDEN":
		return KindScope
	default:
		return KindOther
	}
}

func workItemFromWire(node wireWorkNode) WorkItem {
	if node.Typename != "PullRequest" && node.Typename != "Issue" {
		return WorkItem{}
	}
	if node.Number <= 0 || !validRepoName(node.Repository.NameWithOwner) {
		return WorkItem{}
	}
	page, ok := strictGitHubURL(node.URL)
	if !ok {
		return WorkItem{}
	}
	// A deleted account has no login. Keep the PR/issue and let the row fall
	// back to the ghost initial; an unsafe non-empty login is also dropped.
	author := node.Author.Login
	if author != "" && !safeSegment(author) {
		author = ""
	}
	return WorkItem{
		Kind:      node.Typename,
		Repo:      node.Repository.NameWithOwner,
		Number:    node.Number,
		Title:     node.Title,
		State:     node.State,
		IsDraft:   node.IsDraft,
		Author:    author,
		UpdatedAt: node.UpdatedAt,
		URL:       page,
	}
}

// dedupeWorkItems collapses the same PR or issue reached through an owned repo
// and the involved search, keeping the newest UpdatedAt, then sorts newest
// first.
func dedupeWorkItems(items []WorkItem) []WorkItem {
	indexByKey := make(map[string]int, len(items))
	merged := make([]WorkItem, 0, len(items))
	for _, item := range items {
		if item.Kind == "" || item.Repo == "" || item.Number <= 0 {
			continue
		}
		key := item.Kind + ":" + item.Repo + "#" + strconv.Itoa(item.Number)
		if index, found := indexByKey[key]; found {
			if item.UpdatedAt.After(merged[index].UpdatedAt) {
				merged[index] = item
			}
			continue
		}
		indexByKey[key] = len(merged)
		merged = append(merged, item)
	}
	sort.SliceStable(merged, func(i, j int) bool {
		return merged[i].UpdatedAt.After(merged[j].UpdatedAt)
	})
	return merged
}
