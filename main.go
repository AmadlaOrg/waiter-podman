package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/AmadlaOrg/waiter-podman/podman"
	"github.com/olekukonko/tablewriter"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

const (
	appName = "waiter-podman"
	version = "1.0.0"
)

var rootCmd = &cobra.Command{
	Use:     appName,
	Short:   "Waiter plugin for managing containers via Podman",
	Version: version,
}

var (
	infoOutputFlag string
	infoHeryFlag   bool
)

var infoCmd = &cobra.Command{
	Use:   "info",
	Short: "Show plugin metadata",
	Run: func(cmd *cobra.Command, args []string) {
		metadata := map[string]any{
			"name":    appName,
			"version": version,
			"engine":  "podman",
			"type":    "engine",
			"supports": []string{
				"amadla.org/entity/container@^v1.0.0",
			},
			"description": "Manages containers via Podman",
		}
		if err := writeInfoOutput(os.Stdout, infoOutputFlag, infoHeryFlag, metadata); err != nil {
			fmt.Fprintf(os.Stderr, "Error encoding metadata: %v\n", err)
			os.Exit(1)
		}
	},
}

type heryEnvelope struct {
	Type string `json:"_type" yaml:"_type"`
	Body any    `json:"_body" yaml:"_body"`
}

func writeInfoOutput(w io.Writer, format string, hery bool, data map[string]any) error {
	if hery {
		return writeHeryOutput(w, format, data)
	}

	switch format {
	case "json":
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(data)
	case "yaml":
		bytes, err := yaml.Marshal(data)
		if err != nil {
			return err
		}
		_, err = fmt.Fprint(w, string(bytes))
		return err
	default:
		table := tablewriter.NewWriter(w)
		table.Header("Field", "Value")
		table.Append("Name", fmt.Sprint(data["name"]))
		table.Append("Version", fmt.Sprint(data["version"]))
		table.Append("Engine", fmt.Sprint(data["engine"]))
		if t, ok := data["type"]; ok {
			table.Append("Type", fmt.Sprint(t))
		}
		table.Append("Description", fmt.Sprint(data["description"]))
		if supports, ok := data["supports"].([]string); ok {
			table.Append("Supports", strings.Join(supports, "\n"))
		}
		table.Render()
		return nil
	}
}

func writeHeryOutput(w io.Writer, format string, data map[string]any) error {
	envelope := heryEnvelope{
		Type: "amadla.org/entity/tools/info@v1.0.0",
		Body: data,
	}

	switch format {
	case "json":
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(envelope)
	case "table":
		fmt.Fprintf(w, "_type: %s\n\n", envelope.Type)
		table := tablewriter.NewWriter(w)
		table.Header("Field", "Value")
		table.Append("Name", fmt.Sprint(data["name"]))
		table.Append("Version", fmt.Sprint(data["version"]))
		table.Append("Engine", fmt.Sprint(data["engine"]))
		if t, ok := data["type"]; ok {
			table.Append("Type", fmt.Sprint(t))
		}
		table.Append("Description", fmt.Sprint(data["description"]))
		if supports, ok := data["supports"].([]string); ok {
			table.Append("Supports", strings.Join(supports, "\n"))
		}
		table.Render()
		return nil
	default:
		bytes, err := yaml.Marshal(envelope)
		if err != nil {
			return err
		}
		_, err = fmt.Fprint(w, string(bytes))
		return err
	}
}

var (
	deployFilePath string
	deployName     string
	deployPort     int

	deployCmd = &cobra.Command{
		Use:   "deploy",
		Short: "Deploy a container",
		RunE:  runDeploy,
	}
)

var stopCmd = &cobra.Command{
	Use:   "stop <name>",
	Short: "Stop a container",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		mgr := podman.New()
		if err := mgr.Stop(args[0]); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		fmt.Fprintf(os.Stderr, "Container %q stopped\n", args[0])
		return nil
	},
}

var startCmd = &cobra.Command{
	Use:   "start <name>",
	Short: "Start a container",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		mgr := podman.New()
		if err := mgr.Start(args[0]); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		fmt.Fprintf(os.Stderr, "Container %q started\n", args[0])
		return nil
	},
}

var statusCmd = &cobra.Command{
	Use:   "status <name>",
	Short: "Show container status",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		mgr := podman.New()
		result, err := mgr.Status(args[0])
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		return podman.OutputJSON(result)
	},
}

func init() {
	deployCmd.Flags().StringVarP(&deployFilePath, "file", "f", "", "Input data file (JSON or YAML; use '-' for stdin)")
	_ = deployCmd.MarkFlagRequired("file")
	deployCmd.Flags().StringVar(&deployName, "name", "", "Container name")
	_ = deployCmd.MarkFlagRequired("name")
	deployCmd.Flags().IntVar(&deployPort, "port", 0, "Host port override")

	infoCmd.Flags().StringVarP(&infoOutputFlag, "output", "o", "table", "Output format: table, json, yaml")
	infoCmd.Flags().BoolVar(&infoHeryFlag, "hery", false, "Wrap output in HERY envelope (_type, _body)")

	rootCmd.AddCommand(infoCmd)
	rootCmd.AddCommand(deployCmd)
	rootCmd.AddCommand(stopCmd)
	rootCmd.AddCommand(startCmd)
	rootCmd.AddCommand(statusCmd)
}

// entityInput represents the container entity format.
type entityInput struct {
	Type    string      `json:"_type" yaml:"_type"`
	Extends string      `json:"_extends" yaml:"_extends"`
	Meta    any         `json:"_meta" yaml:"_meta"`
	Body    *entityBody `json:"_body" yaml:"_body"`
}

type entityBody struct {
	Image       string            `json:"image" yaml:"image"`
	Ports       []portMapping     `json:"ports" yaml:"ports"`
	Environment map[string]string `json:"environment" yaml:"environment"`
	Volumes     []volumeMount     `json:"volumes" yaml:"volumes"`
	Healthcheck *healthCheck      `json:"healthcheck" yaml:"healthcheck"`
	Resources   *resourceConfig   `json:"resources" yaml:"resources"`
}

type portMapping struct {
	Container int `json:"container" yaml:"container"`
	Host      int `json:"host" yaml:"host"`
}

type volumeMount struct {
	Source string `json:"source" yaml:"source"`
	Target string `json:"target" yaml:"target"`
}

type healthCheck struct {
	Cmd      string `json:"cmd" yaml:"cmd"`
	Interval string `json:"interval" yaml:"interval"`
	Timeout  string `json:"timeout" yaml:"timeout"`
	Retries  int    `json:"retries" yaml:"retries"`
}

type resourceConfig struct {
	Memory string `json:"memory" yaml:"memory"`
	CPUs   string `json:"cpus" yaml:"cpus"`
}

func runDeploy(cmd *cobra.Command, args []string) error {
	var input io.Reader

	if deployFilePath == "-" {
		input = os.Stdin
	} else {
		f, err := os.Open(deployFilePath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: cannot open file: %v\n", err)
			os.Exit(2)
		}
		defer f.Close()
		input = f
	}

	data, err := io.ReadAll(input)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: cannot read input: %v\n", err)
		os.Exit(2)
	}

	config, err := parseEntityToConfig(data)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: cannot parse input: %v\n", err)
		os.Exit(2)
	}

	// Apply CLI overrides
	config.Name = deployName
	if deployPort > 0 {
		config.HostPort = deployPort
	}

	mgr := podman.New()
	result, err := mgr.Deploy(config)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	return podman.OutputJSON(result)
}

// parseEntityToConfig parses container entity input (JSON or YAML) into a ContainerConfig.
func parseEntityToConfig(data []byte) (*podman.ContainerConfig, error) {
	var entity entityInput

	// Try JSON first
	if err := json.Unmarshal(data, &entity); err != nil {
		// Fall back to YAML
		if err := yaml.Unmarshal(data, &entity); err != nil {
			return nil, fmt.Errorf("input is neither valid JSON nor YAML: %w", err)
		}
	}

	if entity.Body == nil {
		return nil, fmt.Errorf("input missing _body field")
	}

	body := entity.Body
	config := &podman.ContainerConfig{
		Image:       body.Image,
		Environment: body.Environment,
	}

	// Map ports
	if len(body.Ports) > 0 {
		config.ContainerPort = body.Ports[0].Container
		config.HostPort = body.Ports[0].Host
	}

	// Map volumes
	for _, v := range body.Volumes {
		config.Volumes = append(config.Volumes, podman.VolumeMount{
			Source: v.Source,
			Target: v.Target,
		})
	}

	// Map healthcheck
	if body.Healthcheck != nil {
		config.Healthcheck = &podman.HealthcheckConfig{
			Cmd:      body.Healthcheck.Cmd,
			Interval: body.Healthcheck.Interval,
			Timeout:  body.Healthcheck.Timeout,
			Retries:  body.Healthcheck.Retries,
		}
	}

	// Map resources
	if body.Resources != nil {
		config.Memory = body.Resources.Memory
		config.CPUs = body.Resources.CPUs
	}

	return config, nil
}

func main() {
	if err := rootCmd.Execute(); err != nil {
		os.Exit(2)
	}
}
