package repository

import "time"

// MaxChanges bounds the commits and files shown for a pull request.
const MaxChanges = 100

// PullRequest is a pull request as GitHub reports it to the current user.
type PullRequest struct {
	Number       int64
	Title        string
	Open, Merged bool
	// Mergeable is nil while GitHub is still calculating it.
	Mergeable              *bool
	HeadSHA                string
	HeadBranch, BaseBranch string
	HeadRepositoryID       int64
	MergeSHA               string // Empty unless Merged.
	MergedAt               time.Time
	MergedBy               int64 // GitHub user ID, or zero when unknown.
	CreatedAt, UpdatedAt   time.Time
	Commits, Files         int
}

type Commit struct {
	SHA    string `json:"sha"`
	Title  string `json:"title"`
	Author string `json:"author"`
}

type ChangedFile struct {
	Path      string `json:"path"`
	Status    string `json:"status"`
	Additions int    `json:"additions"`
	Deletions int    `json:"deletions"`
}

// Changes lists at most MaxChanges commits and files. FilesTruncated means that more files changed.
type Changes struct {
	Commits        []Commit      `json:"commits"`
	Files          []ChangedFile `json:"files"`
	TotalCommits   int           `json:"total_commits"`
	TotalFiles     int           `json:"total_files"`
	FilesTruncated bool          `json:"files_truncated"`
}

// BranchProgress compares a branch with its base. Head is the commit of a branch without commits of its own, if GitHub names it.
type BranchProgress struct {
	Ahead bool
	Head  string
}

// Check is one check run or commit status. State is failed, running or passed.
type Check struct {
	Name  string  `json:"name"`
	State string  `json:"state"`
	URL   *string `json:"url"`
	// Provider is github_actions or vercel, and nil for any other source. It only selects a logo.
	Provider *string `json:"provider"`
}

// Checks is the CI result of one commit. State is failed, running, passed, none or unavailable.
type Checks struct {
	State string `json:"state"`
	// Denied means that GitHub refused a read, so the App may lack a permission.
	Denied bool `json:"denied"`
	// Limited means that a rate limit of the reading user prevented a read, so the result says nothing about the commit.
	Limited bool    `json:"-"`
	Total   int     `json:"total"`
	Items   []Check `json:"items"`
}
