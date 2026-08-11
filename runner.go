package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"sync"
)

// Job is a single line of the JSONL batch file.
type Job struct {
	ID    string `json:"id"`
	Input string `json:"input"`
}

// Result is the outcome of running the command for one job.
type Result struct {
	ID       string
	ExitCode int
	Err      error
}

// ReadJobs decodes a JSONL stream into jobs. Blank lines are skipped, and ids
// must be present and unique so a half-written batch fails before any child
// process starts.
func ReadJobs(r io.Reader) ([]Job, error) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	jobs := make([]Job, 0, 16)
	seen := make(map[string]bool)
	line := 0
	for scanner.Scan() {
		line++
		text := strings.TrimSpace(scanner.Text())
		if text == "" {
			continue
		}
		var job Job
		if err := json.Unmarshal([]byte(text), &job); err != nil {
			return nil, fmt.Errorf("line %d: %w", line, err)
		}
		if job.ID == "" {
			return nil, fmt.Errorf("line %d: missing id", line)
		}
		if seen[job.ID] {
			return nil, fmt.Errorf("line %d: duplicate id %q", line, job.ID)
		}
		seen[job.ID] = true
		jobs = append(jobs, job)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return jobs, nil
}

// Runner executes a command once per job with a bounded number of workers.
type Runner struct {
	Concurrency int
	Command     []string
	Stdout      io.Writer
	Stderr      io.Writer
}

// Run starts one goroutine per job and lets the semaphore decide how many of
// them may hold a child process at the same time. A limit below one is raised
// to one so the runner stays usable when it is built by hand in tests.
func (r *Runner) Run(ctx context.Context, jobs []Job) []Result {
	results := make([]Result, len(jobs))
	limit := r.Concurrency
	if limit < 1 {
		limit = 1
	}
	sem := make(chan struct{}, limit)
	var wg sync.WaitGroup
	for i, job := range jobs {
		wg.Add(1)
		go func(i int, job Job) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			results[i] = r.runOne(ctx, job)
		}(i, job)
	}
	wg.Wait()
	return results
}

func (r *Runner) runOne(ctx context.Context, job Job) Result {
	args := make([]string, 0, len(r.Command))
	args = append(args, r.Command[1:]...)
	args = append(args, job.Input)
	cmd := exec.CommandContext(ctx, r.Command[0], args...)
	cmd.Stdout = r.Stdout
	cmd.Stderr = r.Stderr
	res := Result{ID: job.ID}
	if err := cmd.Run(); err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			res.ExitCode = exitErr.ExitCode()
			res.Err = fmt.Errorf("job %s exited with code %d", job.ID, res.ExitCode)
			return res
		}
		res.ExitCode = -1
		res.Err = fmt.Errorf("job %s: %w", job.ID, err)
	}
	return res
}

// Summarize counts successes and failures across all results.
func Summarize(results []Result) (ok int, failed int) {
	for _, res := range results {
		if res.Err != nil {
			failed++
			continue
		}
		ok++
	}
	return ok, failed
}
