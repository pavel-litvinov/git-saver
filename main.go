package main

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type project struct {
	PathWithNamespace string `json:"path_with_namespace"`
	SSHURL            string `json:"ssh_url_to_repo"`
	HTTPURL           string `json:"http_url_to_repo"`
}

type groupLocation struct {
	BaseURL  *url.URL
	FullPath string
	Name     string
}

type config struct {
	GroupURL string
	Dest     string
	Token    string
	Protocol string
	Update   bool
}

func main() {
	var cfg config
	flag.StringVar(&cfg.Dest, "dest", "~/RiderProjects", "base directory for downloaded groups")
	flag.StringVar(&cfg.Protocol, "protocol", "auto", "clone protocol: auto, ssh or https")
	flag.BoolVar(&cfg.Update, "update", true, "fetch and fast-forward repositories that already exist")
	flag.Parse()

	if flag.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage: git-saver [flags] <gitlab-group-url>")
		flag.PrintDefaults()
		os.Exit(2)
	}
	cfg.GroupURL = flag.Arg(0)
	cfg.Token = os.Getenv("GITLAB_TOKEN")

	if err := run(cfg); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(cfg config) error {
	cfg.Protocol = resolveProtocol(cfg.Protocol, cfg.Token)
	if cfg.Protocol != "ssh" && cfg.Protocol != "https" {
		return errors.New("protocol must be auto, ssh or https")
	}
	loc, err := parseGroupURL(cfg.GroupURL)
	if err != nil {
		return err
	}
	dest, err := expandHome(cfg.Dest)
	if err != nil {
		return err
	}
	projects, err := listProjects(loc, cfg.Token)
	if err != nil {
		return err
	}
	if len(projects) == 0 {
		fmt.Println("No projects found.")
		return nil
	}

	root := filepath.Join(dest, loc.Name)
	fmt.Printf("Found %d projects; saving to %s (clone via %s)\n", len(projects), root, strings.ToUpper(cfg.Protocol))
	var failures []string
	for _, p := range projects {
		rel, err := projectRelativePath(loc.FullPath, p.PathWithNamespace)
		if err != nil {
			failures = append(failures, fmt.Sprintf("%s: %v", p.PathWithNamespace, err))
			continue
		}
		target := filepath.Join(root, filepath.FromSlash(rel))
		cloneURL := p.SSHURL
		if cfg.Protocol == "https" {
			cloneURL = p.HTTPURL
		}
		if err := syncProject(target, cloneURL, cfg); err != nil {
			failures = append(failures, fmt.Sprintf("%s: %v", p.PathWithNamespace, err))
		}
	}
	if len(failures) > 0 {
		return fmt.Errorf("%d project(s) failed:\n  %s", len(failures), strings.Join(failures, "\n  "))
	}
	return nil
}

func resolveProtocol(protocol, token string) string {
	if protocol != "auto" {
		return protocol
	}
	if token != "" {
		return "https"
	}
	return "ssh"
}

func parseGroupURL(raw string) (groupLocation, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return groupLocation{}, fmt.Errorf("invalid GitLab group URL %q", raw)
	}
	if u.Scheme != "https" && u.Scheme != "http" {
		return groupLocation{}, errors.New("group URL must use http or https")
	}
	fullPath := strings.Trim(strings.TrimSuffix(u.Path, "/-/projects"), "/")
	if fullPath == "" {
		return groupLocation{}, errors.New("group URL must contain a group path")
	}
	u.Path, u.RawPath, u.RawQuery, u.Fragment = "", "", "", ""
	parts := strings.Split(fullPath, "/")
	return groupLocation{BaseURL: u, FullPath: fullPath, Name: parts[len(parts)-1]}, nil
}

func listProjects(loc groupLocation, token string) ([]project, error) {
	client := &http.Client{Timeout: 30 * time.Second}
	var all []project
	for page := 1; ; page++ {
		endpoint := projectsEndpoint(loc)
		q := endpoint.Query()
		q.Set("include_subgroups", "true")
		q.Set("per_page", "100")
		q.Set("page", fmt.Sprint(page))
		q.Set("order_by", "path")
		endpoint.RawQuery = q.Encode()

		req, err := http.NewRequest(http.MethodGet, endpoint.String(), nil)
		if err != nil {
			return nil, err
		}
		if token != "" {
			req.Header.Set("PRIVATE-TOKEN", token)
		}
		resp, err := client.Do(req)
		if err != nil {
			return nil, fmt.Errorf("GitLab API: %w", err)
		}
		body, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		if readErr != nil {
			return nil, readErr
		}
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("GitLab API returned %s: %s", resp.Status, strings.TrimSpace(string(body)))
		}
		var batch []project
		if err := json.Unmarshal(body, &batch); err != nil {
			return nil, fmt.Errorf("decode GitLab response: %w", err)
		}
		all = append(all, batch...)
		if resp.Header.Get("X-Next-Page") == "" {
			break
		}
	}
	return all, nil
}

func projectsEndpoint(loc groupLocation) url.URL {
	endpoint := *loc.BaseURL
	endpoint.Path = "/api/v4/groups/" + loc.FullPath + "/projects"
	endpoint.RawPath = "/api/v4/groups/" + url.PathEscape(loc.FullPath) + "/projects"
	return endpoint
}

func projectRelativePath(groupPath, projectPath string) (string, error) {
	prefix := strings.Trim(groupPath, "/") + "/"
	if !strings.HasPrefix(projectPath, prefix) {
		return "", fmt.Errorf("project is outside group %q", groupPath)
	}
	return strings.TrimPrefix(projectPath, prefix), nil
}

func syncProject(target, cloneURL string, cfg config) error {
	if info, err := os.Stat(target); err == nil {
		if !info.IsDir() {
			return errors.New("destination exists and is not a directory")
		}
		if _, err := os.Stat(filepath.Join(target, ".git")); err != nil {
			empty, emptyErr := isDirEmpty(target)
			if emptyErr != nil {
				return emptyErr
			}
			if !empty {
				return errors.New("destination exists but is not a Git repository")
			}
			fmt.Printf("clone  %s\n", target)
			return runGit(cfg, "", "clone", cloneURL, target)
		}
		if !cfg.Update {
			fmt.Printf("skip   %s\n", target)
			return nil
		}
		fmt.Printf("update %s\n", target)
		return runGit(cfg, target, "pull", "--ff-only")
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	fmt.Printf("clone  %s\n", target)
	return runGit(cfg, "", "clone", cloneURL, target)
}

func isDirEmpty(path string) (bool, error) {
	entries, err := os.ReadDir(path)
	if err != nil {
		return false, err
	}
	return len(entries) == 0, nil
}

func runGit(cfg config, dir string, args ...string) error {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	cmd.Stdin = os.Stdin
	cmd.Env = os.Environ()
	if cfg.Protocol == "https" && cfg.Token != "" {
		auth := base64.StdEncoding.EncodeToString([]byte("oauth2:" + cfg.Token))
		cmd.Env = append(cmd.Env,
			"GIT_CONFIG_COUNT=1",
			"GIT_CONFIG_KEY_0=http.extraHeader",
			"GIT_CONFIG_VALUE_0=Authorization: Basic "+auth,
			"GIT_TERMINAL_PROMPT=0",
		)
	}
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("git %s: %w", args[0], err)
	}
	return nil
}

func expandHome(path string) (string, error) {
	if path == "~" || strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		if path == "~" {
			return home, nil
		}
		return filepath.Join(home, path[2:]), nil
	}
	return filepath.Abs(path)
}
