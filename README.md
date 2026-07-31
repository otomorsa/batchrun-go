# batchrun-go

A small Go tool that runs a shell command once for every line in a JSONL
batch file. It keeps a fixed number of jobs in flight, which is handy when
you are copying sqlite backups and do not want every disk write at once.

## Quick start

```sh
git clone https://github.com/otomorsa/batchrun-go
cd batchrun-go
go build -o batchrun .
```

Write one job per line in `jobs.jsonl`:

```json
{"id": "orders", "input": "/srv/backups/orders.sqlite"}
{"id": "users", "input": "/srv/backups/users.sqlite"}
```

Then hand the file to your script:

```sh
./batchrun jobs.jsonl --concurrency 4 -- ./job.sh
```

## Flags

| Flag | Default | Meaning |
| --- | --- | --- |
| `--concurrency` | `1` | How many jobs may run at the same time. |
| `<jobs.jsonl>` | required | Batch file with one JSON object per line. |
| `--` | required | Everything after it is the command to run. |

The job's `input` value is appended as the last argument of the command, so
`job.sh` above receives the backup path.

## Sample input and output

```text
$ cat jobs.jsonl
{"id": "orders", "input": "/srv/backups/orders.sqlite"}
{"id": "users", "input": "/srv/backups/users.sqlite"}

$ ./batchrun jobs.jsonl --concurrency 2 -- ./job.sh
copying /srv/backups/orders.sqlite
copying /srv/backups/users.sqlite
done: 2 ok, 0 failed
```

Exit codes:

| Code | Meaning |
| --- | --- |
| `0` | Every job finished with status 0. |
| `1` | At least one job failed; details go to stderr. |
| `2` | The flags or the batch file were rejected. |

## How it works

The batch file is read first, so a broken line or a repeated `id` stops the
run before any child process starts. Valid jobs go into a goroutine each, and
a buffered channel caps how many may hold a process at once. Results keep the
order of the input file, and one failing job does not cancel the rest.

## Tests

```sh
go test ./...
go vet ./...
```

Tests are table driven: the parsing cases and the runner cases share the same
shape, so adding a case is usually one struct literal.
