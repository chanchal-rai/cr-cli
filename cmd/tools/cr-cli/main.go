package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type RepoStatus struct {
	Path           string
	Branch         string
	IsClean        bool
	ModifiedFiles  int
	StagedFiles    int
	UntrackedFiles int
	AheadBy        int
	BehindBy       int
	HasConflicts   bool
	DetachedHead   bool
}

type GitHubPR struct {
	Number    int       `json:"number"`
	Title     string    `json:"title"`
	State     string    `json:"state"`
	HTMLURL   string    `json:"html_url"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	Head      struct {
		Ref string `json:"ref"`
	} `json:"head"`
	Base struct {
		Ref string `json:"ref"`
	} `json:"base"`
	User struct {
		Login string `json:"login"`
	} `json:"user"`
	Draft          bool  `json:"draft"`
	Merged         bool  `json:"merged"`
	Mergeable      *bool `json:"mergeable"`
	Comments       int   `json:"comments"`
	Commits        int   `json:"commits"`
	ReviewComments int   `json:"review_comments"`
	Additions      int   `json:"additions"`
	Deletions      int   `json:"deletions"`
}

type GitHubReview struct {
	State string `json:"state"`
	User  struct {
		Login string `json:"login"`
	} `json:"user"`
}

type GitHubRepo struct {
	FullName      string `json:"full_name"`
	DefaultBranch string `json:"default_branch"`
	HTMLURL       string `json:"html_url"`
}

var debugMode bool

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	switch os.Args[1] {
	case "git":
		handleGitCommand()
	case "pr":
		handlePRCommand()
	default:
		fmt.Printf("Unknown command: %s\n\n", os.Args[1])
		printUsage()
		os.Exit(1)
	}
}

func debugLog(format string, args ...interface{}) {
	if debugMode {
		fmt.Printf("[DEBUG] "+format+"\n", args...)
	}
}

func findGitRepositories(rootPath string) ([]string, error) {
	var repos []string
	err := filepath.Walk(rootPath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return nil
		}
		if isGitRepository(path) {
			repos = append(repos, path)
			return filepath.SkipDir
		}
		return nil
	})
	return repos, err
}

func isGitRepository(path string) bool {
	gitPath := filepath.Join(path, ".git")
	info, err := os.Stat(gitPath)
	return err == nil && info.IsDir()
}

func runGitStatus(repoPath string) (string, error) {
	cmd := exec.Command("git", "status")
	cmd.Dir = repoPath
	output, err := cmd.CombinedOutput()
	outputStr := strings.TrimSpace(string(output))
	if err != nil {
		return outputStr, fmt.Errorf("git status failed: %w", err)
	}
	return outputStr, nil
}

func parseGitStatus(repoPath, output string) RepoStatus {
	status := RepoStatus{Path: repoPath, IsClean: false}
	lines := strings.Split(output, "\n")

	for _, line := range lines {
		line = strings.TrimSpace(line)

		if strings.HasPrefix(line, "On branch ") {
			status.Branch = strings.TrimPrefix(line, "On branch ")
		}

		if strings.Contains(line, "HEAD detached") {
			status.DetachedHead = true
			status.Branch = line
		}

		if strings.Contains(line, "nothing to commit") && strings.Contains(line, "working tree clean") {
			status.IsClean = true
		}

		if strings.HasPrefix(line, "modified:") {
			status.ModifiedFiles++
		}

		if strings.HasPrefix(line, "new file:") || strings.HasPrefix(line, "deleted:") || strings.HasPrefix(line, "renamed:") {
			status.StagedFiles++
		}

		if strings.Contains(line, "ahead of") {
			parts := strings.Fields(line)
			for i, part := range parts {
				if part == "by" && i+1 < len(parts) {
					fmt.Sscanf(parts[i+1], "%d", &status.AheadBy)
				}
			}
		}

		if strings.Contains(line, "behind") {
			parts := strings.Fields(line)
			for i, part := range parts {
				if part == "by" && i+1 < len(parts) {
					fmt.Sscanf(parts[i+1], "%d", &status.BehindBy)
				}
			}
		}

		if strings.HasPrefix(line, "both modified:") || strings.HasPrefix(line, "both added:") {
			status.HasConflicts = true
		}
	}

	inUntrackedSection := false
	for _, line := range lines {
		line = strings.TrimSpace(line)

		if strings.HasPrefix(line, "Untracked files:") {
			inUntrackedSection = true
			continue
		}

		if inUntrackedSection {
			if strings.HasPrefix(line, "Changes") || strings.HasPrefix(line, "nothing to") ||
				strings.HasPrefix(line, "no changes") || line == "" {
				break
			}

			if strings.HasPrefix(line, "(use") {
				continue
			}

			if line != "" {
				status.UntrackedFiles++
			}
		}
	}

	return status
}

func displaySummary(statuses []RepoStatus) {
	fmt.Println(strings.Repeat("=", 80))
	fmt.Println("📊 SUMMARY")
	fmt.Println(strings.Repeat("=", 80))
	fmt.Println()

	totalRepos := len(statuses)
	cleanRepos := 0
	reposWithChanges := 0
	totalModified := 0
	totalStaged := 0
	totalUntracked := 0
	reposAhead := 0
	reposBehind := 0
	reposWithConflicts := 0

	var reposNeedingAttention []RepoStatus

	for _, status := range statuses {
		if status.IsClean {
			cleanRepos++
		} else {
			reposWithChanges++
			reposNeedingAttention = append(reposNeedingAttention, status)
		}

		totalModified += status.ModifiedFiles
		totalStaged += status.StagedFiles
		totalUntracked += status.UntrackedFiles

		if status.AheadBy > 0 {
			reposAhead++
		}
		if status.BehindBy > 0 {
			reposBehind++
		}
		if status.HasConflicts {
			reposWithConflicts++
		}
	}

	fmt.Printf("📦 Total Repositories: %d\n", totalRepos)
	fmt.Printf("✅ Clean: %d\n", cleanRepos)
	fmt.Printf("📝 With Changes: %d\n", reposWithChanges)
	fmt.Println()

	if totalModified > 0 || totalStaged > 0 || totalUntracked > 0 {
		fmt.Println("📈 Aggregate File Counts:")
		if totalStaged > 0 {
			fmt.Printf("   📦 Staged: %d file(s)\n", totalStaged)
		}
		if totalModified > 0 {
			fmt.Printf("   ✏️  Modified: %d file(s)\n", totalModified)
		}
		if totalUntracked > 0 {
			fmt.Printf("   ❓ Untracked: %d file(s)\n", totalUntracked)
		}
		fmt.Println()
	}

	if reposAhead > 0 || reposBehind > 0 {
		fmt.Println("🔄 Sync Status:")
		if reposAhead > 0 {
			fmt.Printf("   ⬆️  %d repository(ies) ahead of remote\n", reposAhead)
		}
		if reposBehind > 0 {
			fmt.Printf("   ⬇️  %d repository(ies) behind remote\n", reposBehind)
		}
		fmt.Println()
	}

	if reposWithConflicts > 0 {
		fmt.Printf("⚠️  WARNING: %d repository(ies) have merge conflicts!\n", reposWithConflicts)
		fmt.Println()
	}

	if len(reposNeedingAttention) > 0 {
		fmt.Println("🔔 Repositories Needing Attention:")
		for _, status := range reposNeedingAttention {
			repoName := filepath.Base(status.Path)
			changes := []string{}
			if status.StagedFiles > 0 {
				changes = append(changes, fmt.Sprintf("%d staged", status.StagedFiles))
			}
			if status.ModifiedFiles > 0 {
				changes = append(changes, fmt.Sprintf("%d modified", status.ModifiedFiles))
			}
			if status.UntrackedFiles > 0 {
				changes = append(changes, fmt.Sprintf("%d untracked", status.UntrackedFiles))
			}
			if status.HasConflicts {
				changes = append(changes, "CONFLICTS")
			}
			changesStr := strings.Join(changes, ", ")
			fmt.Printf("   • %s: %s\n", repoName, changesStr)
		}
		fmt.Println()
	}

	fmt.Println(strings.Repeat("=", 80))
	if reposWithChanges == 0 {
		fmt.Println("🎉 All repositories are clean! Great job!")
	} else {
		fmt.Printf("✅ Scan complete. %d repository(ies) need attention.\n", reposWithChanges)
	}
}

func getGitHubToken() string {
	token := os.Getenv("GITHUB_TOKEN")
	if token == "" {
		token = os.Getenv("GITHUB_API_TOKEN")
	}
	return token
}

func createGitHubRequest(url, token string) (*http.Request, error) {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	req.Header.Set("User-Agent", "cr-cli")
	return req, nil
}

func executeGitHubRequest(req *http.Request) ([]byte, error) {
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub API returned status %d: %s", resp.StatusCode, string(body))
	}
	return body, nil
}

func getGitHubRepoName(repoPath string) (string, error) {
	cmd := exec.Command("git", "config", "--get", "remote.origin.url")
	cmd.Dir = repoPath
	output, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("failed to get remote URL: %w", err)
	}

	url := strings.TrimSpace(string(output))
	url = strings.TrimSuffix(url, ".git")

	if strings.HasPrefix(url, "git@github.com:") {
		return strings.TrimPrefix(url, "git@github.com:"), nil
	}
	if strings.HasPrefix(url, "https://github.com/") {
		return strings.TrimPrefix(url, "https://github.com/"), nil
	}
	if strings.HasPrefix(url, "http://github.com/") {
		return strings.TrimPrefix(url, "http://github.com/"), nil
	}

	return "", fmt.Errorf("not a GitHub repository: %s", url)
}

func fetchGitHubPRs(owner, repo string, state string) ([]GitHubPR, error) {
	token := getGitHubToken()
	url := fmt.Sprintf("https://api.github.com/repos/%s/%s/pulls?state=%s&per_page=100", owner, repo, state)

	req, err := createGitHubRequest(url, token)
	if err != nil {
		return nil, err
	}

	body, err := executeGitHubRequest(req)
	if err != nil {
		return nil, err
	}

	var prs []GitHubPR
	if err := json.Unmarshal(body, &prs); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}
	return prs, nil
}

func fetchGitHubRepo(owner, repo string) (*GitHubRepo, error) {
	token := getGitHubToken()
	url := fmt.Sprintf("https://api.github.com/repos/%s/%s", owner, repo)

	req, err := createGitHubRequest(url, token)
	if err != nil {
		return nil, err
	}

	body, err := executeGitHubRequest(req)
	if err != nil {
		return nil, err
	}

	var repoInfo GitHubRepo
	if err := json.Unmarshal(body, &repoInfo); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}
	return &repoInfo, nil
}

func fetchPRReviews(owner, repo string, prNumber int) ([]GitHubReview, error) {
	token := getGitHubToken()
	url := fmt.Sprintf("https://api.github.com/repos/%s/%s/pulls/%d/reviews", owner, repo, prNumber)

	req, err := createGitHubRequest(url, token)
	if err != nil {
		return nil, err
	}

	body, err := executeGitHubRequest(req)
	if err != nil {
		return nil, err
	}

	var reviews []GitHubReview
	if err := json.Unmarshal(body, &reviews); err != nil {
		return nil, err
	}
	return reviews, nil
}

func getCurrentBranch(repoPath string) string {
	cmd := exec.Command("git", "rev-parse", "--abbrev-ref", "HEAD")
	cmd.Dir = repoPath
	output, err := cmd.Output()
	if err != nil {
		return "unknown"
	}
	return strings.TrimSpace(string(output))
}

func countReviewStates(reviews []GitHubReview) (approved, changesRequested, commented int) {
	latestReviews := make(map[string]string)
	for _, review := range reviews {
		latestReviews[review.User.Login] = review.State
	}

	for _, state := range latestReviews {
		switch state {
		case "APPROVED":
			approved++
		case "CHANGES_REQUESTED":
			changesRequested++
		case "COMMENTED":
			commented++
		}
	}
	return
}

func displayPRReviews(approved, changesRequested, commented int) {
	if approved > 0 {
		fmt.Printf("      Reviews: ✅ %d approved", approved)
		if changesRequested > 0 {
			fmt.Printf(", ❌ %d changes requested", changesRequested)
		}
		if commented > 0 {
			fmt.Printf(", 💬 %d commented", commented)
		}
		fmt.Println()
	} else if changesRequested > 0 {
		fmt.Printf("      Reviews: ❌ %d changes requested", changesRequested)
		if commented > 0 {
			fmt.Printf(", 💬 %d commented", commented)
		}
		fmt.Println()
	} else if commented > 0 {
		fmt.Printf("      Reviews: 💬 %d commented\n", commented)
	}
}

func displayCurrentBranchPR(pr *GitHubPR, owner, repo, currentBranch string) {
	fmt.Println()
	fmt.Printf("   🎯 PR for current branch (%s):\n", currentBranch)
	fmt.Printf("      #%d: %s\n", pr.Number, pr.Title)
	fmt.Printf("      Author: @%s\n", pr.User.Login)

	reviews, err := fetchPRReviews(owner, repo, pr.Number)
	if err == nil && len(reviews) > 0 {
		approved, changesRequested, commented := countReviewStates(reviews)
		displayPRReviews(approved, changesRequested, commented)
	} else if err == nil {
		fmt.Println("      Reviews: ⏳ No reviews yet")
	}

	if pr.Mergeable != nil {
		if *pr.Mergeable {
			fmt.Println("      Mergeable: ✅ Yes")
		} else {
			fmt.Println("      Mergeable: ⚠️  No (conflicts or checks failing)")
		}
	}

	if pr.Commits > 0 {
		fmt.Printf("      Changes: %d commit(s), +%d/-%d lines\n", pr.Commits, pr.Additions, pr.Deletions)
	}

	totalComments := pr.Comments + pr.ReviewComments
	if totalComments > 0 {
		fmt.Printf("      Comments: 💬 %d\n", totalComments)
	}

	if pr.Draft {
		fmt.Println("      Status: 🚧 Draft")
	} else {
		fmt.Println("      Status: ✅ Ready for review")
	}

	fmt.Printf("      URL: %s\n", pr.HTMLURL)
	fmt.Println()
}

func displayAllPRs(prs []GitHubPR) {
	fmt.Println("   All open PRs:")
	for _, pr := range prs {
		draftEmoji := ""
		if pr.Draft {
			draftEmoji = " 🚧"
		}
		fmt.Printf("      • #%d: %s (by @%s)%s\n", pr.Number, pr.Title, pr.User.Login, draftEmoji)
	}
}

func handleGitCommand() {
	gitCmd := flag.NewFlagSet("git", flag.ExitOnError)
	gitCmd.BoolVar(&debugMode, "debug", false, "Enable debug output")
	gitCmd.BoolVar(&debugMode, "d", false, "Enable debug output (shorthand)")

	if len(os.Args) < 3 {
		fmt.Println("Error: git command requires an action (e.g., status)")
		fmt.Println("Usage: cr-cli git status [--debug]")
		os.Exit(1)
	}

	action := os.Args[2]
	gitCmd.Parse(os.Args[3:])

	debugLog("Debug mode enabled")
	debugLog("Action: %s", action)

	switch action {
	case "status":
		runGitStatusCommand()
	default:
		fmt.Printf("Unknown git action: %s\n", action)
		fmt.Println("Available actions: status")
		os.Exit(1)
	}
}

func runGitStatusCommand() {
	fmt.Println("🔍 Scanning for Git repositories...")
	fmt.Println()

	currentDir, err := os.Getwd()
	if err != nil {
		fmt.Printf("Error getting current directory: %v\n", err)
		os.Exit(1)
	}

	debugLog("Current directory: %s", currentDir)
	debugLog("Starting repository scan...")

	repos, err := findGitRepositories(currentDir)
	if err != nil {
		fmt.Printf("Error scanning directories: %v\n", err)
		os.Exit(1)
	}

	if len(repos) == 0 {
		fmt.Println("No Git repositories found in current directory.")
		return
	}

	fmt.Printf("Found %d Git repository(ies)\n", len(repos))
	fmt.Println(strings.Repeat("=", 80))
	fmt.Println()

	var allStatuses []RepoStatus

	for i, repo := range repos {
		fmt.Printf("📁 Repository %d/%d: %s\n", i+1, len(repos), repo)
		fmt.Println(strings.Repeat("-", 80))

		output, err := runGitStatus(repo)
		if err != nil {
			fmt.Printf("❌ Error: %v\n", err)
			if output != "" {
				fmt.Printf("Output: %s\n", output)
			}
			fmt.Println()
			continue
		}

		status := parseGitStatus(repo, output)
		allStatuses = append(allStatuses, status)

		fmt.Printf("🔀 Branch: %s\n", status.Branch)

		if status.AheadBy > 0 {
			fmt.Printf("   ⬆️  Ahead by %d commit(s)\n", status.AheadBy)
		}
		if status.BehindBy > 0 {
			fmt.Printf("   ⬇️  Behind by %d commit(s)\n", status.BehindBy)
		}

		if status.IsClean {
			fmt.Println("✅ Status: Clean (no changes)")
		} else {
			fmt.Println("📝 Status: Has changes")
			if status.StagedFiles > 0 {
				fmt.Printf("   📦 Staged files: %d\n", status.StagedFiles)
			}
			if status.ModifiedFiles > 0 {
				fmt.Printf("   ✏️  Modified files: %d\n", status.ModifiedFiles)
			}
			if status.UntrackedFiles > 0 {
				fmt.Printf("   ❓ Untracked files: %d\n", status.UntrackedFiles)
			}
			if status.HasConflicts {
				fmt.Println("   ⚠️  Has merge conflicts!")
			}
		}

		if status.DetachedHead {
			fmt.Println("   ⚠️  Detached HEAD state")
		}

		fmt.Println()
	}

	displaySummary(allStatuses)
}

func handlePRCommand() {
	prCmd := flag.NewFlagSet("pr", flag.ExitOnError)

	if len(os.Args) < 3 {
		fmt.Println("Error: pr command requires an action (e.g., status)")
		fmt.Println("Usage: cr-cli pr status")
		os.Exit(1)
	}

	action := os.Args[2]
	prCmd.Parse(os.Args[3:])

	switch action {
	case "status":
		runPRStatusCommand()
	default:
		fmt.Printf("Unknown pr action: %s\n", action)
		fmt.Println("Available actions: status")
		os.Exit(1)
	}
}

func runPRStatusCommand() {
	fmt.Println("📊 Fetching PR status from GitHub...")
	fmt.Println()

	currentDir, err := os.Getwd()
	if err != nil {
		fmt.Printf("Error getting current directory: %v\n", err)
		os.Exit(1)
	}

	repos, err := findGitRepositories(currentDir)
	if err != nil {
		fmt.Printf("Error scanning directories: %v\n", err)
		os.Exit(1)
	}

	if len(repos) == 0 {
		fmt.Println("No Git repositories found in current directory.")
		return
	}

	fmt.Printf("Found %d Git repository(ies)\n", len(repos))
	fmt.Println(strings.Repeat("=", 80))
	fmt.Println()

	totalPRs := 0
	reposWithPRs := 0

	for i, repo := range repos {
		fmt.Printf("📁 Repository %d/%d: %s\n", i+1, len(repos), repo)
		fmt.Println(strings.Repeat("-", 80))

		repoName, err := getGitHubRepoName(repo)
		if err != nil {
			fmt.Printf("⚠️  Not a GitHub repository or no remote: %v\n", err)
			fmt.Println()
			continue
		}

		parts := strings.Split(repoName, "/")
		if len(parts) != 2 {
			fmt.Printf("⚠️  Invalid repository name format: %s\n", repoName)
			fmt.Println()
			continue
		}
		owner, repoShortName := parts[0], parts[1]

		repoInfo, err := fetchGitHubRepo(owner, repoShortName)
		if err != nil {
			fmt.Printf("❌ Error fetching repo info: %v\n", err)
			fmt.Println()
			continue
		}

		currentBranch := getCurrentBranch(repo)

		fmt.Printf("🔗 GitHub: %s\n", repoName)
		fmt.Printf("🌿 Current Branch: %s\n", currentBranch)
		fmt.Printf("🎯 Default Branch: %s\n", repoInfo.DefaultBranch)
		fmt.Println()

		prs, err := fetchGitHubPRs(owner, repoShortName, "open")
		if err != nil {
			fmt.Printf("❌ Error fetching PRs: %v\n", err)
			fmt.Println()
			continue
		}

		if len(prs) == 0 {
			fmt.Println("✅ No open pull requests")
		} else {
			totalPRs += len(prs)
			reposWithPRs++

			fmt.Printf("📝 %d open pull request(s):\n", len(prs))

			currentBranchPR := (*GitHubPR)(nil)
			for j := range prs {
				if prs[j].Head.Ref == currentBranch {
					currentBranchPR = &prs[j]
					break
				}
			}

			if currentBranchPR != nil {
				displayCurrentBranchPR(currentBranchPR, owner, repoShortName, currentBranch)
			}

			displayAllPRs(prs)
		}

		fmt.Println()
	}

	fmt.Println(strings.Repeat("=", 80))
	fmt.Println("📊 SUMMARY")
	fmt.Println(strings.Repeat("=", 80))
	fmt.Printf("📦 Total Repositories: %d\n", len(repos))
	fmt.Printf("📝 Repositories with PRs: %d\n", reposWithPRs)
	fmt.Printf("📊 Total Open PRs: %d\n", totalPRs)
	fmt.Println(strings.Repeat("=", 80))
}

func printUsage() {
	fmt.Println("cr-cli - A CLI tool for managing multiple Git repositories")
	fmt.Println()
	fmt.Println("Usage:")
	fmt.Println("  cr-cli <command> <action> [flags]")
	fmt.Println()
	fmt.Println("Available Commands:")
	fmt.Println("  git     Git-related operations")
	fmt.Println("  pr      Pull request operations")
	fmt.Println()
	fmt.Println("Examples:")
	fmt.Println("  cr-cli git status           # Check git status of all repositories")
	fmt.Println("  cr-cli git status --debug   # With debug output")
	fmt.Println("  cr-cli git status -d        # With debug output (short)")
	fmt.Println("  cr-cli pr status            # Check PR status of all repositories")
	fmt.Println()
	fmt.Println("Run 'cr-cli <command> --help' for more information about a command.")
}
