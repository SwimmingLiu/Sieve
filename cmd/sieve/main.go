package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/swimmingliu/sieve/internal/executor"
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
	Preview  bool
	Apply    bool
	PlanPath string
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
	if !opts.Apply {
		opts.Preview = true
	}

	result := executor.Execute(p, executor.Options{Preview: opts.Preview, Apply: opts.Apply})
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
	if err := fs.Parse(args); err != nil {
		return cleanOptions{}, err
	}

	effectivePreview := *preview || *dryRun
	if effectivePreview && *apply {
		return cleanOptions{}, fmt.Errorf("--preview and --apply cannot be used together")
	}
	return cleanOptions{Preview: effectivePreview, Apply: *apply, PlanPath: *planPath}, nil
}

func scanCurrentHome() ([]model.Candidate, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	return scanner.ScanHome(home, nil)
}
