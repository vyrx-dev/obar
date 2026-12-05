package github

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
)

// Followers is the profile's recent follower logins and its total. Total is
// filled even when the recent list failed, so the card can keep the count.
type Followers struct {
	Total  int
	Recent []string
}

// Star is one repository's stargazer total and its most recent logins.
type Star struct {
	Repo   string
	Total  int
	Recent []string
}

// maxStarredRepos bounds the per-open stargazer reads to three repositories.
const maxStarredRepos = 3

// Followers reads the signed-in user's follower total and the five most recent
// logins.
func (c *Client) Followers(ctx context.Context) (Followers, error) {
	ctx, cancel := context.WithTimeout(ctx, profileTimeout)
	defer cancel()

	response, err := c.call(ctx, profileTimeout, getArgs("user")...)
	if err != nil {
		return Followers{}, err
	}
	var user struct {
		Followers int `json:"followers"`
	}
	if err := json.Unmarshal(response.Body, &user); err != nil {
		return Followers{}, Failure{Kind: KindDecode}
	}

	followers := Followers{Total: user.Followers}
	response, err = c.call(ctx, profileTimeout, getArgs("user/followers?per_page=5")...)
	if err != nil {
		return followers, err
	}
	var users []struct {
		Login string `json:"login"`
	}
	if err := json.Unmarshal(response.Body, &users); err != nil {
		return followers, Failure{Kind: KindDecode}
	}
	for _, entry := range users {
		if entry.Login != "" {
			followers.Recent = append(followers.Recent, entry.Login)
		}
	}
	return followers, nil
}

// Stars reads the user's repositories, keeps the three with the most stars and
// their five most recent stargazers. A failing stargazer read leaves that
// repo's total in place without recent names.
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
		if response, err := c.call(ctx, profileTimeout,
			getArgs("repos/"+repo.FullName+"/stargazers?per_page=5")...); err == nil {
			var users []struct {
				Login string `json:"login"`
			}
			if json.Unmarshal(response.Body, &users) == nil {
				for _, entry := range users {
					if entry.Login != "" && !containsLogin(star.Recent, entry.Login) {
						star.Recent = append(star.Recent, entry.Login)
					}
				}
			}
		}
		stars = append(stars, star)
	}
	return stars, nil
}

func containsLogin(logins []string, login string) bool {
	for _, existing := range logins {
		if strings.EqualFold(existing, login) {
			return true
		}
	}
	return false
}
