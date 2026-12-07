package main

import (
	"context"
	"strings"
	"testing"
)

func TestReadJobs(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    int
		wantErr string
	}{
		{name: "single job", input: `{"id":"a","input":"one.sqlite"}`, want: 1},
		{name: "blank lines skipped", input: "{\"id\":\"a\"}\n\n{\"id\":\"b\"}\n", want: 2},
		{name: "whitespace only lines", input: "{\"id\":\"a\"}\n   \n{\"id\":\"b\"}\n", want: 2},
		{name: "missing id", input: `{"input":"x"}`, wantErr: "missing id"},
		{name: "duplicate id", input: "{\"id\":\"a\"}\n{\"id\":\"a\"}\n", wantErr: "duplicate id"},
		{name: "broken json", input: `{"id":`, wantErr: "line 1"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			jobs, err := ReadJobs(strings.NewReader(tc.input))
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("want error with %q, got %v", tc.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(jobs) != tc.want {
				t.Fatalf("want %d jobs, got %d", tc.want, len(jobs))
			}
		})
	}
}

func TestParseArgs(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		wantFile string
		wantConc int
		wantCmd  int
		wantErr  bool
	}{
		{name: "defaults", args: []string{"jobs.jsonl", "--", "sh", "-c", "true"}, wantFile: "jobs.jsonl", wantConc: 1, wantCmd: 3},
		{name: "explicit concurrency", args: []string{"--concurrency", "4", "jobs.jsonl", "--", "job.sh"}, wantFile: "jobs.jsonl", wantConc: 4, wantCmd: 1},
		{name: "missing separator", args: []string{"jobs.jsonl"}, wantErr: true},
		{name: "missing command", args: []string{"jobs.jsonl", "--"}, wantErr: true},
		{name: "zero concurrency", args: []string{"--concurrency", "0", "jobs.jsonl", "--", "x"}, wantErr: true},
		{name: "two jobs files", args: []string{"a.jsonl", "b.jsonl", "--", "x"}, wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			opts, err := parseArgs(tc.args)
			if tc.wantErr {
				if err == nil {
					t.Fatal("want an error, got none")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if opts.jobsFile != tc.wantFile || opts.concurrency != tc.wantConc || len(opts.command) != tc.wantCmd {
				t.Fatalf("unexpected options: %+v", opts)
			}
		})
	}
}

func TestRunKeepsOrderAndReportsFailures(t *testing.T) {
	jobs := []Job{{ID: "a", Input: "one"}, {ID: "b", Input: "two"}, {ID: "c", Input: "three"}}
	runner := &Runner{Concurrency: 2, Command: []string{"sh", "-c", "test \"$0\" != two"}}
	results := runner.Run(context.Background(), jobs)
	if len(results) != len(jobs) {
		t.Fatalf("want %d results, got %d", len(jobs), len(results))
	}
	for i, res := range results {
		if res.ID != jobs[i].ID {
			t.Fatalf("result %d has id %q", i, res.ID)
		}
	}
	if results[1].Err == nil || results[1].ExitCode != 1 {
		t.Fatalf("job b should fail with code 1: %+v", results[1])
	}
	if results[0].Err != nil || results[2].Err != nil {
		t.Fatal("jobs a and c should pass")
	}
	ok, failed := Summarize(results)
	if ok != 2 || failed != 1 {
		t.Fatalf("want 2 ok and 1 failed, got %d and %d", ok, failed)
	}
}

func TestRunClampsConcurrency(t *testing.T) {
	runner := &Runner{Concurrency: 0, Command: []string{"sh", "-c", "true"}}
	results := runner.Run(context.Background(), []Job{{ID: "a"}, {ID: "b"}})
	if len(results) != 2 {
		t.Fatalf("want 2 results, got %d", len(results))
	}
	for _, res := range results {
		if res.Err != nil {
			t.Fatalf("job %s failed: %v", res.ID, res.Err)
		}
	}
}
