package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestIsGitRepository(t *testing.T) {
	t.Run("Should return true for valid git repository", func(t *testing.T) {
		tmpDir := t.TempDir()
		gitDir := filepath.Join(tmpDir, ".git")
		err := os.Mkdir(gitDir, 0755)
		if err != nil {
			t.Fatalf("Failed to create .git directory: %v", err)
		}

		result := isGitRepository(tmpDir)
		if !result {
			t.Error("Expected true for directory with .git folder")
		}
	})

	t.Run("Should return false for non-git directory", func(t *testing.T) {
		tmpDir := t.TempDir()

		result := isGitRepository(tmpDir)
		if result {
			t.Error("Expected false for directory without .git folder")
		}
	})

	t.Run("Should return false for non-existent directory", func(t *testing.T) {
		result := isGitRepository("/nonexistent/path")
		if result {
			t.Error("Expected false for non-existent directory")
		}
	})
}

func TestParseGitStatus(t *testing.T) {
	t.Run("Should parse clean repository status", func(t *testing.T) {
		output := `On branch main
Your branch is up to date with 'origin/main'.

nothing to commit, working tree clean`

		status := parseGitStatus("/test/repo", output)

		if status.Branch != "main" {
			t.Errorf("Expected branch 'main', got '%s'", status.Branch)
		}
		if !status.IsClean {
			t.Error("Expected repository to be clean")
		}
		if status.ModifiedFiles != 0 {
			t.Errorf("Expected 0 modified files, got %d", status.ModifiedFiles)
		}
	})

	t.Run("Should parse repository with modified files", func(t *testing.T) {
		output := `On branch feature-branch
Your branch is up to date with 'origin/feature-branch'.

Changes not staged for commit:
  (use "git add <file>..." to update what will be committed)
  (use "git restore <file>..." to discard changes in working directory)
	modified:   file1.go
	modified:   file2.go

no changes added to commit (use "git add" and/or "git commit -a")`

		status := parseGitStatus("/test/repo", output)

		if status.Branch != "feature-branch" {
			t.Errorf("Expected branch 'feature-branch', got '%s'", status.Branch)
		}
		if status.IsClean {
			t.Error("Expected repository to have changes")
		}
		if status.ModifiedFiles != 2 {
			t.Errorf("Expected 2 modified files, got %d", status.ModifiedFiles)
		}
	})

	t.Run("Should parse repository with staged files", func(t *testing.T) {
		output := `On branch main
Your branch is up to date with 'origin/main'.

Changes to be committed:
  (use "git restore --staged <file>..." to unstage)
	new file:   new.go
	deleted:    old.go
	renamed:    a.go -> b.go`

		status := parseGitStatus("/test/repo", output)

		if status.StagedFiles != 3 {
			t.Errorf("Expected 3 staged files, got %d", status.StagedFiles)
		}
	})

	t.Run("Should parse repository with untracked files", func(t *testing.T) {
		output := `On branch main
Your branch is up to date with 'origin/main'.

Untracked files:
  (use "git add <file>..." to include in what will be committed)
	untracked1.go
	untracked2.go
	untracked3.go

nothing added to commit but untracked files present (use "git add" to track)`

		status := parseGitStatus("/test/repo", output)

		if status.UntrackedFiles != 3 {
			t.Errorf("Expected 3 untracked files, got %d", status.UntrackedFiles)
		}
	})

	t.Run("Should parse repository ahead of remote", func(t *testing.T) {
		output := `On branch main
Your branch is ahead of 'origin/main' by 3 commits.
  (use "git push" to publish your local commits)

nothing to commit, working tree clean`

		status := parseGitStatus("/test/repo", output)

		if status.AheadBy != 3 {
			t.Errorf("Expected ahead by 3, got %d", status.AheadBy)
		}
	})

	t.Run("Should parse repository behind remote", func(t *testing.T) {
		output := `On branch main
Your branch is behind 'origin/main' by 2 commits, and can be fast-forwarded.
  (use "git pull" to update your local branch)

nothing to commit, working tree clean`

		status := parseGitStatus("/test/repo", output)

		if status.BehindBy != 2 {
			t.Errorf("Expected behind by 2, got %d", status.BehindBy)
		}
	})

	t.Run("Should detect merge conflicts", func(t *testing.T) {
		output := `On branch main
You have unmerged paths.
  (fix conflicts and run "git commit")
  (use "git merge --abort" to abort the merge)

Unmerged paths:
  (use "git add <file>..." to mark resolution)
	both modified:   conflicted.go
	both added:      another.go

no changes added to commit (use "git add" and/or "git commit -a")`

		status := parseGitStatus("/test/repo", output)

		if !status.HasConflicts {
			t.Error("Expected repository to have conflicts")
		}
	})

	t.Run("Should detect detached HEAD", func(t *testing.T) {
		output := `HEAD detached at abc1234
nothing to commit, working tree clean`

		status := parseGitStatus("/test/repo", output)

		if !status.DetachedHead {
			t.Error("Expected detached HEAD to be detected")
		}
	})
}

func TestGetGitHubRepoName(t *testing.T) {
	t.Run("Should parse SSH URL", func(t *testing.T) {
		tmpDir := t.TempDir()

		cmd := exec.Command("git", "init")
		cmd.Dir = tmpDir
		if err := cmd.Run(); err != nil {
			t.Skipf("git not available or failed to init: %v", err)
		}

		cmd = exec.Command("git", "remote", "add", "origin", "git@github.com:owner/repo.git")
		cmd.Dir = tmpDir
		if err := cmd.Run(); err != nil {
			t.Fatalf("Failed to add remote: %v", err)
		}

		name, err := getGitHubRepoName(tmpDir)
		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}

		expected := "owner/repo"
		if name != expected {
			t.Errorf("Expected '%s', got '%s'", expected, name)
		}
	})

	t.Run("Should parse HTTPS URL", func(t *testing.T) {
		tmpDir := t.TempDir()

		cmd := exec.Command("git", "init")
		cmd.Dir = tmpDir
		if err := cmd.Run(); err != nil {
			t.Skipf("git not available or failed to init: %v", err)
		}

		cmd = exec.Command("git", "remote", "add", "origin", "https://github.com/owner/repo.git")
		cmd.Dir = tmpDir
		if err := cmd.Run(); err != nil {
			t.Fatalf("Failed to add remote: %v", err)
		}

		name, err := getGitHubRepoName(tmpDir)
		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}

		expected := "owner/repo"
		if name != expected {
			t.Errorf("Expected '%s', got '%s'", expected, name)
		}
	})

	t.Run("Should return error for non-GitHub URL", func(t *testing.T) {
		tmpDir := t.TempDir()

		cmd := exec.Command("git", "init")
		cmd.Dir = tmpDir
		if err := cmd.Run(); err != nil {
			t.Skipf("git not available or failed to init: %v", err)
		}

		cmd = exec.Command("git", "remote", "add", "origin", "git@gitlab.com:owner/repo.git")
		cmd.Dir = tmpDir
		if err := cmd.Run(); err != nil {
			t.Fatalf("Failed to add remote: %v", err)
		}

		_, err := getGitHubRepoName(tmpDir)
		if err == nil {
			t.Error("Expected error for non-GitHub URL")
		}
	})
}

func TestCountReviewStates(t *testing.T) {
	t.Run("Should count review states correctly", func(t *testing.T) {
		reviews := []GitHubReview{
			{State: "APPROVED", User: struct {
				Login string `json:"login"`
			}{Login: "user1"}},
			{State: "APPROVED", User: struct {
				Login string `json:"login"`
			}{Login: "user2"}},
			{State: "CHANGES_REQUESTED", User: struct {
				Login string `json:"login"`
			}{Login: "user3"}},
			{State: "COMMENTED", User: struct {
				Login string `json:"login"`
			}{Login: "user4"}},
		}

		approved, changesRequested, commented := countReviewStates(reviews)

		if approved != 2 {
			t.Errorf("Expected 2 approved, got %d", approved)
		}
		if changesRequested != 1 {
			t.Errorf("Expected 1 changes requested, got %d", changesRequested)
		}
		if commented != 1 {
			t.Errorf("Expected 1 commented, got %d", commented)
		}
	})

	t.Run("Should use latest review per user", func(t *testing.T) {
		reviews := []GitHubReview{
			{State: "CHANGES_REQUESTED", User: struct {
				Login string `json:"login"`
			}{Login: "user1"}},
			{State: "APPROVED", User: struct {
				Login string `json:"login"`
			}{Login: "user1"}},
		}

		approved, changesRequested, commented := countReviewStates(reviews)

		if approved != 1 {
			t.Errorf("Expected 1 approved, got %d", approved)
		}
		if changesRequested != 0 {
			t.Errorf("Expected 0 changes requested, got %d", changesRequested)
		}
		if commented != 0 {
			t.Errorf("Expected 0 commented, got %d", commented)
		}
	})

	t.Run("Should handle empty reviews", func(t *testing.T) {
		reviews := []GitHubReview{}

		approved, changesRequested, commented := countReviewStates(reviews)

		if approved != 0 || changesRequested != 0 || commented != 0 {
			t.Error("Expected all counts to be 0 for empty reviews")
		}
	})
}

func TestGetGitHubToken(t *testing.T) {
	t.Run("Should return GITHUB_TOKEN if set", func(t *testing.T) {
		os.Setenv("GITHUB_TOKEN", "test-token")
		defer os.Unsetenv("GITHUB_TOKEN")

		token := getGitHubToken()
		if token != "test-token" {
			t.Errorf("Expected 'test-token', got '%s'", token)
		}
	})

	t.Run("Should return GITHUB_API_TOKEN if GITHUB_TOKEN not set", func(t *testing.T) {
		os.Unsetenv("GITHUB_TOKEN")
		os.Setenv("GITHUB_API_TOKEN", "api-token")
		defer os.Unsetenv("GITHUB_API_TOKEN")

		token := getGitHubToken()
		if token != "api-token" {
			t.Errorf("Expected 'api-token', got '%s'", token)
		}
	})

	t.Run("Should return empty string if no token set", func(t *testing.T) {
		os.Unsetenv("GITHUB_TOKEN")
		os.Unsetenv("GITHUB_API_TOKEN")

		token := getGitHubToken()
		if token != "" {
			t.Errorf("Expected empty string, got '%s'", token)
		}
	})
}

func TestDebugLog(t *testing.T) {
	t.Run("Should not panic when called", func(t *testing.T) {
		defer func() {
			if r := recover(); r != nil {
				t.Errorf("debugLog panicked: %v", r)
			}
		}()

		debugMode = false
		debugLog("test message")

		debugMode = true
		debugLog("test message with args: %s %d", "hello", 123)
		debugMode = false
	})
}

func TestFindGitRepositories(t *testing.T) {
	t.Run("Should find git repositories", func(t *testing.T) {
		tmpDir := t.TempDir()

		repo1 := filepath.Join(tmpDir, "repo1")
		repo2 := filepath.Join(tmpDir, "repo2")
		nonRepo := filepath.Join(tmpDir, "not-a-repo")

		os.Mkdir(repo1, 0755)
		os.Mkdir(filepath.Join(repo1, ".git"), 0755)

		os.Mkdir(repo2, 0755)
		os.Mkdir(filepath.Join(repo2, ".git"), 0755)

		os.Mkdir(nonRepo, 0755)

		repos, err := findGitRepositories(tmpDir)
		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}

		if len(repos) != 2 {
			t.Errorf("Expected 2 repositories, found %d", len(repos))
		}
	})

	t.Run("Should not recurse into git repositories", func(t *testing.T) {
		tmpDir := t.TempDir()

		parentRepo := filepath.Join(tmpDir, "parent")
		nestedRepo := filepath.Join(parentRepo, "nested")

		os.MkdirAll(nestedRepo, 0755)
		os.Mkdir(filepath.Join(parentRepo, ".git"), 0755)
		os.Mkdir(filepath.Join(nestedRepo, ".git"), 0755)

		repos, err := findGitRepositories(tmpDir)
		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}

		if len(repos) != 1 {
			t.Errorf("Expected 1 repository (parent only), found %d", len(repos))
		}
		if repos[0] != parentRepo {
			t.Errorf("Expected parent repo, got %s", repos[0])
		}
	})

	t.Run("Should return empty slice for directory without repos", func(t *testing.T) {
		tmpDir := t.TempDir()

		os.Mkdir(filepath.Join(tmpDir, "folder1"), 0755)
		os.Mkdir(filepath.Join(tmpDir, "folder2"), 0755)

		repos, err := findGitRepositories(tmpDir)
		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}

		if len(repos) != 0 {
			t.Errorf("Expected 0 repositories, found %d", len(repos))
		}
	})
}

func TestFetchRepoSummary(t *testing.T) {
	t.Run("Should send error for non-git directory", func(t *testing.T) {
		tmpDir := t.TempDir()
		resultChan := make(chan RepoSummary, 1)

		go fetchRepoSummary(tmpDir, resultChan)

		summary := <-resultChan

		if summary.Error == "" {
			t.Error("Expected error for non-git directory")
		}
		if summary.Name != filepath.Base(tmpDir) {
			t.Errorf("Expected name %s, got %s", filepath.Base(tmpDir), summary.Name)
		}
	})

	t.Run("Should handle channel communication", func(t *testing.T) {
		tmpDir := t.TempDir()
		resultChan := make(chan RepoSummary, 1)

		go fetchRepoSummary(tmpDir, resultChan)

		select {
		case summary := <-resultChan:
			if summary.Name == "" {
				t.Error("Expected summary with name")
			}
		case <-time.After(5 * time.Second):
			t.Error("Timeout waiting for result")
		}
	})

	t.Run("Should not close the channel", func(t *testing.T) {
		tmpDir := t.TempDir()
		resultChan := make(chan RepoSummary, 2)

		go fetchRepoSummary(tmpDir, resultChan)
		<-resultChan

		select {
		case _, ok := <-resultChan:
			if !ok {
				t.Error("Channel should not be closed by fetchRepoSummary")
			}
		default:
		}
	})
}

func TestConcurrentProcessing(t *testing.T) {
	t.Run("Should process multiple repos concurrently", func(t *testing.T) {
		tmpDir := t.TempDir()

		repo1 := filepath.Join(tmpDir, "repo1")
		repo2 := filepath.Join(tmpDir, "repo2")
		repo3 := filepath.Join(tmpDir, "repo3")

		os.Mkdir(repo1, 0755)
		os.Mkdir(repo2, 0755)
		os.Mkdir(repo3, 0755)

		repos := []string{repo1, repo2, repo3}
		resultChan := make(chan RepoSummary, len(repos))

		for _, repo := range repos {
			go fetchRepoSummary(repo, resultChan)
		}

		received := 0
		timeout := time.After(10 * time.Second)

		for i := 0; i < len(repos); i++ {
			select {
			case summary := <-resultChan:
				received++
				if summary.Name == "" {
					t.Error("Expected summary with name")
				}
			case <-timeout:
				t.Fatalf("Timeout: only received %d/%d results", received, len(repos))
			}
		}

		if received != len(repos) {
			t.Errorf("Expected %d results, got %d", len(repos), received)
		}
	})

	t.Run("Should handle concurrent writes to channel safely", func(t *testing.T) {
		tmpDir := t.TempDir()
		numRepos := 10
		repos := make([]string, numRepos)

		for i := 0; i < numRepos; i++ {
			repoDir := filepath.Join(tmpDir, fmt.Sprintf("repo%d", i))
			os.Mkdir(repoDir, 0755)
			repos[i] = repoDir
		}

		resultChan := make(chan RepoSummary, numRepos)

		for _, repo := range repos {
			go fetchRepoSummary(repo, resultChan)
		}

		results := make(map[string]bool)
		for i := 0; i < numRepos; i++ {
			summary := <-resultChan
			if results[summary.Name] {
				t.Errorf("Duplicate result for %s", summary.Name)
			}
			results[summary.Name] = true
		}

		if len(results) != numRepos {
			t.Errorf("Expected %d unique results, got %d", numRepos, len(results))
		}
	})
}

func TestRepoSummaryStruct(t *testing.T) {
	t.Run("Should create RepoSummary with error", func(t *testing.T) {
		summary := RepoSummary{
			Name:  "test-repo",
			Error: "test error",
		}

		if summary.Name != "test-repo" {
			t.Errorf("Expected name 'test-repo', got '%s'", summary.Name)
		}
		if summary.Error != "test error" {
			t.Errorf("Expected error 'test error', got '%s'", summary.Error)
		}
	})

	t.Run("Should create RepoSummary with status", func(t *testing.T) {
		summary := RepoSummary{
			Name:          "test-repo",
			CurrentBranch: "main",
			DefaultBranch: "main",
			Status:        "No open PRs",
		}

		if summary.CurrentBranch != "main" {
			t.Errorf("Expected branch 'main', got '%s'", summary.CurrentBranch)
		}
		if summary.Status != "No open PRs" {
			t.Errorf("Expected status 'No open PRs', got '%s'", summary.Status)
		}
	})
}
