package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
)

const usageText = `usage: batchrun [--concurrency N] <jobs.jsonl> -- <command...>

Each job input is appended as the last argument of the command.
`

var errJobsFailed = errors.New("one or more jobs failed")

// options is the fully parsed command line.
type options struct {
	jobsFile    string
	concurrency int
	command     []string
}

// parseArgs splits the line at the -- separator, then parses the left side as
// flags plus exactly one positional jobs file.
func parseArgs(args []string) (options, error) {
	opts := options{concurrency: 1}
	sep := -1
	for i, arg := range args {
		if arg == "--" {
			sep = i
			break
		}
	}
	if sep == -1 {
		return opts, fmt.Errorf("missing -- before the command")
	}
	if sep == len(args)-1 {
		return opts, fmt.Errorf("missing command after --")
	}
	opts.command = args[sep+1:]
	fs := flag.NewFlagSet("batchrun", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.IntVar(&opts.concurrency, "concurrency", 1, "maximum parallel jobs")
	if err := fs.Parse(args[:sep]); err != nil {
		return opts, err
	}
	if fs.NArg() != 1 {
		return opts, fmt.Errorf("expected one jobs file, got %d", fs.NArg())
	}
	opts.jobsFile = fs.Arg(0)
	if opts.concurrency < 1 {
		return opts, fmt.Errorf("concurrency must be at least 1")
	}
	return opts, nil
}

func main() {
	err := run(os.Args[1:], os.Stdout, os.Stderr)
	switch {
	case err == nil:
	case errors.Is(err, errJobsFailed):
		os.Exit(1)
	default:
		fmt.Fprintf(os.Stderr, "batchrun: %v\n\n%s", err, usageText)
		os.Exit(2)
	}
}

func run(args []string, stdout, stderr io.Writer) error {
	opts, err := parseArgs(args)
	if err != nil {
		return err
	}
	file, err := os.Open(opts.jobsFile)
	if err != nil {
		return err
	}
	defer file.Close()
	jobs, err := ReadJobs(file)
	if err != nil {
		return err
	}
	runner := &Runner{
		Concurrency: opts.concurrency,
		Command:     opts.command,
		Stdout:      stdout,
		Stderr:      stderr,
	}
	results := runner.Run(context.Background(), jobs)
	for _, res := range results {
		if res.Err != nil {
			fmt.Fprintf(stderr, "failed %s: %v\n", res.ID, res.Err)
		}
	}
	ok, failed := Summarize(results)
	fmt.Fprintf(stdout, "done: %d ok, %d failed\n", ok, failed)
	if failed > 0 {
		return errJobsFailed
	}
	return nil
}
