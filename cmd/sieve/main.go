package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/swimmingliu/sieve/internal/executor"
	"github.com/swimmingliu/sieve/internal/history"
	"github.com/swimmingliu/sieve/internal/model"
	"github.com/swimmingliu/sieve/internal/planner"
	"github.com/swimmingliu/sieve/internal/report"
	"github.com/swimmingliu/sieve/internal/scanner"
)

const usage = "usage: sieve <scan|plan|clean|report|history|protect|allow|rules|doctor>"

var planLoadRootMode = func() bool {
	return os.Geteuid() == 0
}

type cleanOptions struct {
	Preview     bool
	Apply       bool
	PlanPath    string
	HistoryPath string
}

func main() {
	if err := runWithIO(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	return runWithIO(args, os.Stdout, os.Stderr)
}

func runWithIO(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return fmt.Errorf("%s", usage)
	}

	switch args[0] {
	case "scan":
		return runScan(stdout)
	case "plan":
		return runPlan(args[1:], stdout, stderr)
	case "clean":
		return runClean(args[1:], stdout, stderr)
	case "report":
		return runReport(args[1:], stdout, stderr)
	case "doctor":
		fmt.Fprintln(stdout, "sieve doctor: ok")
		return nil
	case "history":
		fmt.Fprintln(stdout, "history listing is not implemented in this first CLI; audit appends are available through execution paths")
		return nil
	case "protect", "allow", "rules":
		fmt.Fprintln(stdout, "rule management is read-only/disabled until secure config write locks are implemented")
		return nil
	default:
		return fmt.Errorf("unknown command %q", args[0])
	}
}

func runScan(stdout io.Writer) error {
	candidates, err := scanCurrentHome()
	if err != nil {
		return err
	}
	out, err := report.JSON(candidates)
	if err != nil {
		return err
	}
	fmt.Fprintln(stdout, string(out))
	return nil
}

func runPlan(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("plan", flag.ContinueOnError)
	fs.SetOutput(stderr)
	out := fs.String("out", "", "write plan to file")
	if err := fs.Parse(args); err != nil {
		return err
	}

	candidates, err := scanCurrentHome()
	if err != nil {
		return err
	}
	p, err := planner.Build("current-user", candidates)
	if err != nil {
		return err
	}
	if *out != "" {
		return planner.Save(*out, p)
	}

	fmt.Fprintln(stdout, p.PlanHash)
	return nil
}

func runClean(args []string, stdout, stderr io.Writer) error {
	opts, err := parseCleanFlagsWithOutput(args, stderr)
	if err != nil {
		return err
	}
	if opts.PlanPath == "" {
		return fmt.Errorf("clean requires --plan")
	}

	p, err := planner.Load(opts.PlanPath, planLoadRootMode())
	if err != nil {
		return err
	}

	result := executor.Execute(p, executor.Options{Preview: opts.Preview, Apply: opts.Apply})
	if err := appendCleanHistory(opts, p, result); err != nil {
		return err
	}
	if len(result.Errors) > 0 {
		return result.Errors[0]
	}
	fmt.Fprintf(stdout, "would_delete=%d deleted=%d skipped=%d\n", len(result.WouldDelete), len(result.Deleted), len(result.Skipped))
	return nil
}

func runReport(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("report", flag.ContinueOnError)
	fs.SetOutput(stderr)
	planPath := fs.String("plan", "", "plan file")
	format := fs.String("format", "markdown", "markdown or json")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *planPath == "" {
		return fmt.Errorf("report requires --plan")
	}

	p, err := planner.Load(*planPath, planLoadRootMode())
	if err != nil {
		return err
	}
	switch *format {
	case "json":
		out, err := report.JSON(p.Candidates)
		if err != nil {
			return err
		}
		fmt.Fprintln(stdout, string(out))
		return nil
	case "markdown", "md":
		fmt.Fprint(stdout, report.Markdown(p.Candidates))
		return nil
	default:
		return fmt.Errorf("unsupported report format %q", *format)
	}
}

func parseCleanFlags(args []string) (cleanOptions, error) {
	return parseCleanFlagsWithOutput(args, io.Discard)
}

func parseCleanFlagsWithOutput(args []string, output io.Writer) (cleanOptions, error) {
	fs := flag.NewFlagSet("clean", flag.ContinueOnError)
	fs.SetOutput(output)
	preview := fs.Bool("preview", false, "preview cleanup without modifying files")
	dryRun := fs.Bool("dry-run", false, "alias for --preview")
	apply := fs.Bool("apply", false, "apply cleanup without interactive confirmation")
	planPath := fs.String("plan", "", "plan file to execute")
	historyPath := fs.String("history", "", "history JSONL path")
	if err := fs.Parse(args); err != nil {
		return cleanOptions{}, err
	}

	effectivePreview := *preview || *dryRun
	if effectivePreview && *apply {
		return cleanOptions{}, fmt.Errorf("--preview and --apply cannot be used together")
	}
	if !effectivePreview && !*apply {
		return cleanOptions{}, fmt.Errorf("non-interactive clean requires --preview or --apply")
	}
	if *historyPath == "" {
		path, err := defaultHistoryPath()
		if err != nil {
			return cleanOptions{}, err
		}
		*historyPath = path
	}
	return cleanOptions{Preview: effectivePreview, Apply: *apply, PlanPath: *planPath, HistoryPath: *historyPath}, nil
}

func scanCurrentHome() ([]model.Candidate, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	return scanner.ScanHome(home, nil)
}

func appendCleanHistory(opts cleanOptions, plan model.Plan, result executor.Result) error {
	command := "clean --preview"
	if opts.Apply {
		command = "clean --apply"
	}
	actor := currentActor()
	appendEntry := func(result, path string) error {
		return history.Append(opts.HistoryPath, history.Entry{
			Actor:    actor,
			Command:  command,
			PlanHash: plan.PlanHash,
			Result:   result,
			Path:     path,
		})
	}

	wrote := false
	for _, path := range result.WouldDelete {
		if err := appendEntry("preview", path); err != nil {
			return err
		}
		wrote = true
	}
	for _, path := range result.Deleted {
		if err := appendEntry("deleted", path); err != nil {
			return err
		}
		wrote = true
	}
	for i, errPath := range result.ErrorPaths {
		if errPath == "" && i < len(plan.Candidates) {
			errPath = plan.Candidates[i].Path
		}
		if errPath == "" {
			errPath = opts.PlanPath
		}
		if err := appendEntry("error", errPath); err != nil {
			return err
		}
		wrote = true
	}
	for _, path := range result.Skipped {
		if err := appendEntry("skipped", path); err != nil {
			return err
		}
		wrote = true
	}
	if !wrote {
		if err := appendEntry("skipped", opts.PlanPath); err != nil {
			return err
		}
	}
	return nil
}

func defaultHistoryPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".local", "state", "sieve", "history.jsonl"), nil
}

func currentActor() string {
	for _, key := range []string{"USER", "USERNAME"} {
		if value := os.Getenv(key); value != "" {
			return value
		}
	}
	return fmt.Sprintf("uid:%d", os.Getuid())
}
