package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/fatih/color"
	"github.com/olekukonko/tablewriter"
	"github.com/spf13/cobra"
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

var (
	debugMode bool
	version   = "2.0.0"

	green   = color.New(color.FgGreen).SprintFunc()
	red     = color.New(color.FgRed).SprintFunc()
	yellow  = color.New(color.FgYellow).SprintFunc()
	blue    = color.New(color.FgBlue).SprintFunc()
	cyan    = color.New(color.FgCyan).SprintFunc()
	magenta = color.New(color.FgMagenta).SprintFunc()
	bold    = color.New(color.Bold).SprintFunc()

	greenBold  = color.New(color.FgGreen, color.Bold).SprintFunc()
	redBold    = color.New(color.FgRed, color.Bold).SprintFunc()
	yellowBold = color.New(color.FgYellow, color.Bold).SprintFunc()
	blueBold   = color.New(color.FgBlue, color.Bold).SprintFunc()
)

var rootCmd = &cobra.Command{
	Use:     "cr-cli",
	Version: version,
	Short:   "A beautiful CLI tool for managing multiple Git repositories",
	Long: cyan(`cr-cli helps you manage multiple Git repositories efficiently.

✨ Features:
  • Colorful, attractive output
  • Scan git status across repositories
  • Fetch PR information from GitHub
  • Beautiful table formatting
  • Debug mode for troubleshooting`),
}

func main() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, red(err))
		os.Exit(1)
	}
}

func init() {
	rootCmd.PersistentFlags().BoolVarP(&debugMode, "debug", "d", false, "Enable debug output")
	rootCmd.AddCommand(gitCmd)
	rootCmd.AddCommand(prCmd)
}

var gitCmd = &cobra.Command{
	Use:   "git",
	Short: "Git-related operations",
	Long:  cyan("Perform git operations across multiple repositories."),
}

var gitStatusCmd = &cobra.Command{
	Use:   "status",
	Short: "Check git status of all repositories",
	Long: cyan(`Scans for Git repositories in the current directory and shows their status.

This includes branch information, modified files, staged files, and untracked files.`),
	Run: func(cmd *cobra.Command, args []string) {
		runGitStatusCommand()
	},
}

var prCmd = &cobra.Command{
	Use:   "pr",
	Short: "Pull request operations",
	Long:  cyan("Fetch and display pull request information from GitHub."),
}

var prStatusCmd = &cobra.Command{
	Use:   "status",
	Short: "Check PR status of all repositories",
	Long: cyan(`Scans for Git repositories and fetches their pull request status from GitHub.

Shows open PRs, reviews, and status for the current branch.`),
	Run: func(cmd *cobra.Command, args []string) {
		runPRStatusCommand()
	},
}

func init() {
	gitCmd.AddCommand(gitStatusCmd)
	prCmd.AddCommand(prStatusCmd)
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
	fmt.Println()
	fmt.Println(blueBold("═══════════════════════════════════════════════════════════════════════════════"))
	fmt.Println(blueBold("                                   📊 SUMMARY                                   "))
	fmt.Println(blueBold("═══════════════════════════════════════════════════════════════════════════════"))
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

	table := tablewriter.NewWriter(os.Stdout)
	table.Append([]string{cyan("Metric"), cyan("Count")})
	table.Append([]string{"📦 Total Repositories", fmt.Sprintf("%d", totalRepos)})
	table.Append([]string{green("✅ Clean"), green(fmt.Sprintf("%d", cleanRepos))})
	if reposWithChanges > 0 {
		table.Append([]string{yellow("📝 With Changes"), yellow(fmt.Sprintf("%d", reposWithChanges))})
	} else {
		table.Append([]string{"📝 With Changes", fmt.Sprintf("%d", reposWithChanges)})
	}
	table.Render()
	fmt.Println()

	if totalModified > 0 || totalStaged > 0 || totalUntracked > 0 {
		fmt.Println(cyan("📈 Aggregate File Counts:"))
		fileTable := tablewriter.NewWriter(os.Stdout)
		fileTable.Append([]string{cyan("Type"), cyan("Count")})

		if totalStaged > 0 {
			fileTable.Append([]string{blue("📦 Staged"), blue(fmt.Sprintf("%d", totalStaged))})
		}
		if totalModified > 0 {
			fileTable.Append([]string{yellow("✏️  Modified"), yellow(fmt.Sprintf("%d", totalModified))})
		}
		if totalUntracked > 0 {
			fileTable.Append([]string{magenta("❓ Untracked"), magenta(fmt.Sprintf("%d", totalUntracked))})
		}
		fileTable.Render()
		fmt.Println()
	}

	if reposAhead > 0 || reposBehind > 0 {
		fmt.Println(cyan("🔄 Sync Status:"))
		syncTable := tablewriter.NewWriter(os.Stdout)

		if reposAhead > 0 {
			syncTable.Append([]string{green("⬆️  Ahead of remote"), green(fmt.Sprintf("%d repos", reposAhead))})
		}
		if reposBehind > 0 {
			syncTable.Append([]string{yellow("⬇️  Behind remote"), yellow(fmt.Sprintf("%d repos", reposBehind))})
		}
		syncTable.Render()
		fmt.Println()
	}

	if reposWithConflicts > 0 {
		fmt.Println(redBold("⚠️  WARNING: " + fmt.Sprintf("%d repository(ies) have merge conflicts!", reposWithConflicts)))
		fmt.Println()
	}

	if len(reposNeedingAttention) > 0 {
		fmt.Println(yellowBold("🔔 Repositories Needing Attention:"))
		attentionTable := tablewriter.NewWriter(os.Stdout)
		attentionTable.Append([]string{yellow("Repository"), yellow("Changes")})

		for _, status := range reposNeedingAttention {
			repoName := filepath.Base(status.Path)
			changes := []string{}
			if status.StagedFiles > 0 {
				changes = append(changes, blue(fmt.Sprintf("%d staged", status.StagedFiles)))
			}
			if status.ModifiedFiles > 0 {
				changes = append(changes, yellow(fmt.Sprintf("%d modified", status.ModifiedFiles)))
			}
			if status.UntrackedFiles > 0 {
				changes = append(changes, magenta(fmt.Sprintf("%d untracked", status.UntrackedFiles)))
			}
			if status.HasConflicts {
				changes = append(changes, red("CONFLICTS"))
			}
			changesStr := strings.Join(changes, ", ")
			attentionTable.Append([]string{bold(repoName), changesStr})
		}
		attentionTable.Render()
		fmt.Println()
	}

	fmt.Println(blueBold("═══════════════════════════════════════════════════════════════════════════════"))
	if reposWithChanges == 0 {
		fmt.Println(greenBold("🎉 All repositories are clean! Great job!"))
	} else {
		fmt.Println(yellowBold(fmt.Sprintf("✅ Scan complete. %d repository(ies) need attention.", reposWithChanges)))
	}
	fmt.Println(blueBold("═══════════════════════════════════════════════════════════════════════════════"))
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

func runGitStatusCommand() {
	fmt.Println(cyan("🔍 Scanning for Git repositories..."))
	fmt.Println()

	currentDir, err := os.Getwd()
	if err != nil {
		fmt.Println(red("Error getting current directory:"), err)
		os.Exit(1)
	}

	debugLog("Current directory: %s", currentDir)
	debugLog("Starting repository scan...")

	repos, err := findGitRepositories(currentDir)
	if err != nil {
		fmt.Println(red("Error scanning directories:"), err)
		os.Exit(1)
	}

	if len(repos) == 0 {
		fmt.Println(yellow("No Git repositories found in current directory."))
		return
	}

	fmt.Println(bold(fmt.Sprintf("Found %d Git repository(ies)", len(repos))))
	fmt.Println(blue(strings.Repeat("═", 80)))
	fmt.Println()

	var allStatuses []RepoStatus

	for i, repo := range repos {
		fmt.Println(blueBold(fmt.Sprintf("📁 Repository %d/%d: %s", i+1, len(repos), filepath.Base(repo))))
		fmt.Println(cyan(strings.Repeat("─", 80)))

		output, err := runGitStatus(repo)
		if err != nil {
			fmt.Println(red("❌ Error:"), err)
			if output != "" {
				fmt.Println(yellow("Output:"), output)
			}
			fmt.Println()
			continue
		}

		status := parseGitStatus(repo, output)
		allStatuses = append(allStatuses, status)

		fmt.Println(cyan("🔀 Branch:"), bold(status.Branch))

		if status.AheadBy > 0 {
			fmt.Println(green(fmt.Sprintf("   ⬆️  Ahead by %d commit(s)", status.AheadBy)))
		}
		if status.BehindBy > 0 {
			fmt.Println(yellow(fmt.Sprintf("   ⬇️  Behind by %d commit(s)", status.BehindBy)))
		}

		if status.IsClean {
			fmt.Println(greenBold("✅ Status: Clean (no changes)"))
		} else {
			fmt.Println(yellowBold("📝 Status: Has changes"))
			if status.StagedFiles > 0 {
				fmt.Println(blue(fmt.Sprintf("   📦 Staged files: %d", status.StagedFiles)))
			}
			if status.ModifiedFiles > 0 {
				fmt.Println(yellow(fmt.Sprintf("   ✏️  Modified files: %d", status.ModifiedFiles)))
			}
			if status.UntrackedFiles > 0 {
				fmt.Println(magenta(fmt.Sprintf("   ❓ Untracked files: %d", status.UntrackedFiles)))
			}
			if status.HasConflicts {
				fmt.Println(redBold("   ⚠️  Has merge conflicts!"))
			}
		}

		if status.DetachedHead {
			fmt.Println(yellow("   ⚠️  Detached HEAD state"))
		}

		fmt.Println()
	}

	displaySummary(allStatuses)
}

type RepoSummary struct {
	Name          string
	CurrentBranch string
	DefaultBranch string
	Status        string
	Error         string
}

func fetchRepoSummary(repo string, resultChan chan<- RepoSummary) {
	summary := RepoSummary{
		Name: filepath.Base(repo),
	}

	repoName, err := getGitHubRepoName(repo)
	if err != nil {
		summary.Error = "Not a GitHub repo"
		resultChan <- summary
		return
	}

	parts := strings.Split(repoName, "/")
	if len(parts) != 2 {
		summary.Error = "Invalid repo format"
		resultChan <- summary
		return
	}
	owner, repoShortName := parts[0], parts[1]

	repoInfo, err := fetchGitHubRepo(owner, repoShortName)
	if err != nil {
		summary.Error = "Failed to fetch repo info"
		resultChan <- summary
		return
	}

	currentBranch := getCurrentBranch(repo)
	summary.CurrentBranch = currentBranch
	summary.DefaultBranch = repoInfo.DefaultBranch

	prs, err := fetchGitHubPRs(owner, repoShortName, "open")
	if err != nil {
		summary.Error = "Failed to fetch PRs"
		resultChan <- summary
		return
	}

	isOnDefaultBranch := currentBranch == repoInfo.DefaultBranch

	if isOnDefaultBranch {
		if len(prs) == 0 {
			summary.Status = green("No open PRs")
		} else {
			summary.Status = yellow(fmt.Sprintf("%d open PR(s)", len(prs)))
		}
	} else {
		currentBranchPR := (*GitHubPR)(nil)
		for j := range prs {
			if prs[j].Head.Ref == currentBranch {
				currentBranchPR = &prs[j]
				break
			}
		}

		if currentBranchPR == nil {
			summary.Status = yellow("No PR for this branch")
		} else {
			reviews, _ := fetchPRReviews(owner, repoShortName, currentBranchPR.Number)
			approved, changesRequested, _ := countReviewStates(reviews)

			statusParts := []string{fmt.Sprintf("PR #%d", currentBranchPR.Number)}

			if currentBranchPR.Draft {
				statusParts = append(statusParts, yellow("Draft"))
			}

			if approved > 0 {
				statusParts = append(statusParts, green(fmt.Sprintf("✅ %d", approved)))
			}
			if changesRequested > 0 {
				statusParts = append(statusParts, red(fmt.Sprintf("❌ %d", changesRequested)))
			}

			if currentBranchPR.Mergeable != nil {
				if *currentBranchPR.Mergeable {
					statusParts = append(statusParts, green("Mergeable"))
				} else {
					statusParts = append(statusParts, red("Conflicts"))
				}
			}

			summary.Status = strings.Join(statusParts, " | ")
		}
	}

	resultChan <- summary
}

func runPRStatusCommand() {
	fmt.Println(cyan("📊 Fetching PR status from GitHub..."))
	fmt.Println()

	currentDir, err := os.Getwd()
	if err != nil {
		fmt.Println(red("Error getting current directory:"), err)
		os.Exit(1)
	}

	repos, err := findGitRepositories(currentDir)
	if err != nil {
		fmt.Println(red("Error scanning directories:"), err)
		os.Exit(1)
	}

	if len(repos) == 0 {
		fmt.Println(yellow("No Git repositories found in current directory."))
		return
	}

	fmt.Println(bold(fmt.Sprintf("Found %d Git repository(ies), fetching PR information...", len(repos))))
	fmt.Println()
	fmt.Println(blueBold("═══════════════════════════════════════════════════════════════════════════════"))
	fmt.Println(blueBold("                              📊 REPOSITORY SUMMARY                             "))
	fmt.Println(blueBold("═══════════════════════════════════════════════════════════════════════════════"))
	fmt.Println()

	table := tablewriter.NewWriter(os.Stdout)
	table.Append([]string{cyan("Repository"), cyan("Current Branch"), cyan("Status")})

	resultChan := make(chan RepoSummary, len(repos))
	var wg sync.WaitGroup

	for _, repo := range repos {
		wg.Add(1)
		go func(r string) {
			defer wg.Done()
			fetchRepoSummary(r, resultChan)
		}(repo)
	}

	go func() {
		wg.Wait()
		close(resultChan)
	}()

	count := 0
	for summary := range resultChan {
		count++

		var row []string
		if summary.Error != "" {
			row = []string{summary.Name, "-", red(summary.Error)}
		} else {
			var branchInfo string
			if summary.CurrentBranch == summary.DefaultBranch {
				branchInfo = blue(fmt.Sprintf("%s (default)", summary.CurrentBranch))
			} else {
				branchInfo = magenta(summary.CurrentBranch)
			}
			row = []string{bold(summary.Name), branchInfo, summary.Status}
		}

		table.Append(row)

		// fmt.Printf(cyan("✓ Fetched %d/%d: %s\n"), count, len(repos), summary.Name)
	}

	fmt.Println()
	table.Render()
	fmt.Println()
	fmt.Println(blueBold("═══════════════════════════════════════════════════════════════════════════════"))
}
