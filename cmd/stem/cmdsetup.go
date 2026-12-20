package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/opentendril/opentendril/cmd/stem/internal/substrateconfig"
	"gopkg.in/yaml.v3"
)

func runSetupCmd(args []string) {
	if len(args) == 0 {
		printSetupUsage()
		return
	}

	switch strings.ToLower(strings.TrimSpace(args[0])) {
	case "substrate":
		runSetupSubstrateCmd()
	case "-h", "--help", "help":
		printSetupUsage()
	default:
		fmt.Fprintf(os.Stderr, "Unknown setup command: %s\n", args[0])
		printSetupUsage()
		os.Exit(1)
	}
}

func runSetupSubstrateCmd() {
	if err := executeSetupSubstrate(); err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		os.Exit(1)
	}
}

// executeSetupSubstrate performs the compatibility setup after the command
// adapter has selected the substrate subcommand. The Pollen gate is first so
// delegated invocations cannot reach prompts or Substrate registry mutation.
func executeSetupSubstrate() error {
	if pollen := strings.TrimSpace(os.Getenv(envPollenCLI)); pollen != "" {
		return fmt.Errorf("setup substrate is Botanist-only and refuses declared Pollen %q before prompts or Substrate configuration access", pollen)
	}

	reader := bufio.NewReader(os.Stdin)

	fmt.Fprintln(os.Stderr, "OpenTendril Substrate bootstrap")

	choices := substrateChoices{}

	var err error
	choices.remoteURL, err = promptSetupValue(reader, "Target Git remote URL", "https://github.com/opentendril/opentendril.git")
	if err != nil {
		return fmt.Errorf("Failed to read remote URL: %v", err)
	}

	authMethod, err := promptSetupValue(reader, "Auth method (pat/ssh/none/app)", "pat")
	if err != nil {
		return fmt.Errorf("Failed to read auth method: %v", err)
	}
	switch strings.ToLower(strings.TrimSpace(authMethod)) {
	case "ssh":
		choices.authMethod = "ssh"
		choices.authKey, _ = promptSetupValue(reader, "SSH private key path", "~/.ssh/id_ed25519")
	case "none":
		choices.authMethod = "none"
	case "app":
		choices.authMethod = "app"
		choices.appID, _ = promptSetupValue(reader, "GitHub App ID", "")
		choices.appKeyPath, _ = promptSetupValue(reader, "GitHub App private key path (.pem)", "~/.tendril/app.private-key.pem")
	default:
		choices.authMethod = "pat"
		choices.authEnv, _ = promptSetupValue(reader, "PAT environment variable name", "GITHUB_TOKEN")
	}

	checkoutMode, _ := promptSetupValue(reader, "Checkout mode (ephemeral/managed/path)", "ephemeral")
	switch strings.ToLower(strings.TrimSpace(checkoutMode)) {
	case "managed":
		choices.checkoutMode = "managed"
	case "path":
		choices.checkoutMode = "path"
		choices.checkoutPath, _ = promptSetupValue(reader, "Checkout directory", "~/ot-workspaces/substrate")
	default:
		choices.checkoutMode = "ephemeral"
	}

	signMethod, _ := promptSetupValue(reader, "Commit signing (none/ssh/gpg)", "none")
	switch strings.ToLower(strings.TrimSpace(signMethod)) {
	case "ssh":
		choices.signMethod = "ssh"
		choices.signKey, _ = promptSetupValue(reader, "SSH signing key path", "~/.ssh/id_ed25519")
	case "gpg":
		choices.signMethod = "gpg"
		choices.signKey, _ = promptSetupValue(reader, "GPG signing key id", "")
	}

	result, err := substrateconfig.MutateCanonical(func(root *yaml.Node) error {
		return addCompatibilitySubstrate(root, choices)
	})
	if err != nil {
		return fmt.Errorf("Failed to update Substrate registry: %v", err)
	}

	if result.ImportedLegacy {
		fmt.Fprintf(os.Stderr, "Imported legacy substrate registry from %s\n", result.Source)
	}
	if result.LegacyIgnored {
		fmt.Fprintf(os.Stderr, "Ignored legacy substrate registry at %s; canonical registry is active\n", result.LegacyPath)
	}
	fmt.Fprintf(os.Stderr, "Wrote substrate config to %s\n", result.Destination)
	fmt.Fprintln(os.Stderr, "MCP configuration snippet:")

	snippet := substrateMCPConfigSnippet()
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(snippet); err != nil {
		return fmt.Errorf("Failed to encode MCP configuration snippet: %v", err)
	}

	fmt.Fprintln(os.Stderr, `Substrate "default-workspace" is ready.

Start the Stem (PORT defaults to 18881):
  tendril serve

Start direct coding with:
  tendril chat --substrate default-workspace -- <verification command...>

With exactly one Substrate configured, --substrate may be omitted:
  tendril chat -- go test ./...

Enter the coding goal at the prompt. Further input while a Seed is active
continues the same Phytomer. The terminal reports the Seed handle, Phytomer
identity, safe progress, and Fruit branch/commit on settlement.`)
	return nil
}

func addCompatibilitySubstrate(root *yaml.Node, choices substrateChoices) error {
	template, err := parseMappingFragment(formatSubstratesYAML(choices))
	if err != nil {
		return fmt.Errorf("parse compatibility Substrate: %w", err)
	}
	templateSubstrates, _ := mapValue(template, "substrates")
	if templateSubstrates == nil {
		return fmt.Errorf("compatibility Substrate template has no substrates")
	}
	defaultWorkspace, _ := mapValue(templateSubstrates, "default-workspace")
	if defaultWorkspace == nil {
		return fmt.Errorf("compatibility Substrate template has no default-workspace")
	}
	substrates, err := getOrCreateMapping(root, "substrates")
	if err != nil {
		return err
	}
	return setMapEntry(substrates, "default-workspace", defaultWorkspace, false)
}

func promptSetupValue(reader *bufio.Reader, label, defaultValue string) (string, error) {
	fmt.Fprintf(os.Stderr, "%s [%s]: ", label, defaultValue)
	line, err := reader.ReadString('\n')
	if err != nil && len(line) == 0 {
		return "", err
	}

	value := strings.TrimSpace(line)
	if value == "" {
		value = strings.TrimSpace(defaultValue)
	}
	return value, nil
}

// substrateChoices holds the answers gathered by `tendril setup substrate`.
type substrateChoices struct {
	remoteURL    string
	authMethod   string // pat | ssh | none | app
	authEnv      string // pat
	authKey      string // ssh
	appID        string // app
	appKeyPath   string // app
	checkoutMode string // ephemeral | managed | path
	checkoutPath string // path mode
	signMethod   string // "" | ssh | gpg
	signKey      string
}

func formatSubstratesYAML(c substrateChoices) string {
	var b strings.Builder
	b.WriteString("substrates:\n")
	b.WriteString("  default-workspace:\n")
	fmt.Fprintf(&b, "    url: %q\n", strings.TrimSpace(c.remoteURL))
	b.WriteString("    branch: \"main\"\n")

	switch c.authMethod {
	case "ssh":
		b.WriteString("    auth:\n      method: ssh\n")
		fmt.Fprintf(&b, "      key: %q\n", strings.TrimSpace(c.authKey))
	case "none":
		b.WriteString("    auth:\n      method: none\n")
	case "app":
		b.WriteString("    auth:\n      method: app\n")
		fmt.Fprintf(&b, "      appId: %q\n", strings.TrimSpace(c.appID))
		fmt.Fprintf(&b, "      privateKeyPath: %q\n", strings.TrimSpace(c.appKeyPath))
	default:
		// Scalar form keeps the config compact and back-compatible.
		fmt.Fprintf(&b, "    auth: %q\n", strings.TrimSpace(c.authEnv))
	}

	if mode := strings.TrimSpace(c.checkoutMode); mode != "" && mode != "ephemeral" {
		fmt.Fprintf(&b, "    checkout:\n      mode: %s\n", mode)
		if mode == "path" && strings.TrimSpace(c.checkoutPath) != "" {
			fmt.Fprintf(&b, "      path: %q\n", strings.TrimSpace(c.checkoutPath))
		}
	}

	if method := strings.TrimSpace(c.signMethod); method != "" {
		fmt.Fprintf(&b, "    sign:\n      method: %s\n", method)
		if strings.TrimSpace(c.signKey) != "" {
			fmt.Fprintf(&b, "      key: %q\n", strings.TrimSpace(c.signKey))
		}
	}

	b.WriteString("    provider: docker\n")
	return b.String()
}

type setupMCPConfigSnippet struct {
	MCPServers map[string]setupMCPServer `json:"mcpServers"`
}

type setupMCPServer struct {
	Command string   `json:"command"`
	Args    []string `json:"args"`
}

func substrateMCPConfigSnippet() setupMCPConfigSnippet {
	return setupMCPConfigSnippet{
		MCPServers: map[string]setupMCPServer{
			"opentendril": {
				Command: "tendril",
				Args:    []string{"mcp"},
			},
		},
	}
}

func printSetupUsage() {
	fmt.Println("Usage: tendril setup substrate")
	fmt.Println("  substrate  Bootstrap ~/.tendril/substrates.yaml for an isolated Substrate workspace")
}
