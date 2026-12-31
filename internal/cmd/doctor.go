package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

// check is one line of the doctor's report. A check with a fix has failed.
type check struct {
	label, detail, fix string
}

func NewCmdDoctor() *cobra.Command {
	return &cobra.Command{
		Use:   "doctor",
		Short: "Check the setup",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			checks, err := runChecks()
			if err != nil {
				return err
			}
			if !printChecks(cmd, checks) {
				return errors.New("some checks failed")
			}
			return nil
		},
	}
}

// runChecks inspects the setup without changing it.
func runChecks() ([]check, error) {
	cfg, err := loadConfig()
	if err != nil {
		return nil, err
	}

	host := check{label: "Chrome extension connection"}
	if program, err := installedProgram(); err != nil {
		host.detail = "not installed"
		host.fix = "Install Agent Terminal again"
	} else if _, err := os.Stat(program); err != nil {
		host.detail = program + " no longer exists"
		host.fix = "Install Agent Terminal again"
	} else {
		host.detail = program
	}

	browser := check{label: "agent-browser"}
	if path, err := findExecutable("agent-browser", cfg.path()); err != nil {
		browser.detail = "not found"
		browser.fix = "Run: npm install -g agent-browser. If it is still not found, install Agent Terminal again"
	} else if err := runVersion(path, cfg.path()); err != nil {
		browser.detail = fmt.Sprintf("%s does not run: %v", path, err)
		browser.fix = "Run: npm install -g agent-browser"
	} else {
		browser.detail = path
	}

	found := check{label: "Agents", detail: strings.Join(installedAgents(cfg.path()), ", ")}
	if found.detail == "" {
		found.detail = "none found"
		found.fix = "Install one of " + strings.Join(agents, ", ") + ". If it is still not found, install Agent Terminal again"
	}

	return []check{host, browser, found}, nil
}

// runVersion checks that a program runs, by asking for its version.
func runVersion(program, path string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, program, "--version")
	cmd.Env = append(os.Environ(), "PATH="+path)
	return cmd.Run()
}

// installedProgram returns the program that Chrome starts for the extension.
func installedProgram() (string, error) {
	data, err := os.ReadFile(nativeHostManifestPath())
	if err != nil {
		return "", err
	}
	var manifest struct {
		Path string `json:"path"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		return "", err
	}
	return manifest.Path, nil
}

// printChecks writes a report and tells whether every check passed.
func printChecks(cmd *cobra.Command, checks []check) bool {
	ok := true
	for _, c := range checks {
		mark := "✓"
		if c.fix != "" {
			mark, ok = "✗", false
		}
		cmd.PrintErrf("%s %s: %s\n", mark, c.label, c.detail)
		if c.fix != "" {
			cmd.PrintErrf("    %s\n", c.fix)
		}
	}
	return ok
}

// doctorResult is the reply to the Settings page.
type doctorResult struct {
	OK      bool   `json:"ok"`
	Message string `json:"message"`
}

func summarizeChecks(checks []check) doctorResult {
	var problems []string
	for _, c := range checks {
		if c.fix != "" {
			problems = append(problems, fmt.Sprintf("%s: %s. %s.", c.label, c.detail, c.fix))
		}
	}
	if len(problems) > 0 {
		return doctorResult{Message: strings.Join(problems, "\n")}
	}
	return doctorResult{OK: true, Message: "Ready."}
}
