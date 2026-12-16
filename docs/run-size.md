# Run size

How large a run Trustabl Discover v1 handles, what it costs in time, memory and disk, and the limits that set the ceiling.

## What v1 supports

Runs of up to **100,000 agents**, the largest size measured. Larger runs are not measured.

At that size the run's own work (correlating, scoring, and writing the JSON and SARIF reports) took about a minute and at most 2.5 GiB of memory, and the JSON report was 163 MiB. The time the connectors take to read your sources comes on top: a connector's pass may run 10 minutes by default, a pass over the repos of a large org up to 6 hours, and the machine scan 5 minutes.

Time and memory grow in a straight line with the number of agents: about half a millisecond and 25 KiB of memory for each one.

## Measured

The run's own work, a push of the result to a stand-in Console on the same machine, and the files it wrote. Each agent came with one and a half observations on average.

| Agents | Observations | Time | Peak memory | JSON | SARIF | SARIF, gzipped | SARIF results | Push (parts) |
|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 1,000 | 1,500 | 0.6 s | 54 MiB | 1.6 MiB | 466 KiB | 18 KiB | 250 | 0.3 s (1) |
| 10,000 | 15,000 | 5.9 s | 314 MiB | 16.3 MiB | 4.5 MiB | 155 KiB | 2,500 | 2.5 s (10) |
| 25,000 | 37,500 | 13.6 s | 705 MiB | 40.7 MiB | 11.2 MiB | 379 KiB | 6,250 | 6.1 s (25) |
| 50,000 | 75,000 | 26.4 s | 1.17 GiB | 81.5 MiB | 22.4 MiB | 750 KiB | 12,500 | 7.1 s (50) |
| 100,000 | 150,000 | 49.4 s | 2.38 GiB | 163.5 MiB | 44.8 MiB | 1.5 MiB | 25,000 | 24.0 s (100) |

That is Windows 11 on a 12-core Intel Core i7-12700K (20 threads) with 32 GB of memory and an NVMe SSD, built with Go 1.26.8. Earlier runs at 100,000 agents, built with Go 1.25, took 53 and 67 seconds, so allow for some spread.

On Linux (WSL 2, Ubuntu, on the same machine, limited to 8 GB):

| Agents | Time | Peak memory | Push |
|---:|---:|---:|---:|
| 1,000 | 0.3 s | 52 MiB | 0.2 s |
| 10,000 | 3.3 s | 269 MiB | 1.5 s |
| 25,000 | 8.0 s | 618 MiB | 3.7 s |
| 50,000 | 16.4 s | 1.14 GiB | 7.4 s |
| 100,000 | 33.6 s | 2.24 GiB | 15.1 s |

The file sizes are the same on both.

Peak memory is what the operating system reports for the whole process at its peak: the peak working set on Windows, the peak resident set on Linux.

## The files

- **JSON** grows by about 1.7 KB for each agent at this mix. An agent seen by more sources carries more observations, and each observation adds to the file. `push FILE` reads a report of at most 256 MiB: about 150,000 agents at this mix, and fewer when agents carry more observations.
- **SARIF** holds one result for each agent declared in code, each possible agent in code that no key could name, and each repo setup with findings. Every other agent goes into the run's properties, without names. [GitHub code scanning](https://docs.github.com/en/code-security/code-scanning/integrating-with-code-scanning/sarif-support-for-code-scanning) refuses a SARIF file over 10 MB gzipped, or a run with more than 25,000 results. A report with more than 25,000 of those results therefore cannot be uploaded to code scanning. At this mix, 100,000 agents make exactly 25,000. Code scanning also keeps only the 5,000 most severe results of a run, which at this mix is reached at 20,000 agents. The gzipped sizes above come from made-up names that repeat. Real names and paths compress less, so expect a larger file.
- **The push** sends at most 1,000 observations and 2 MiB in one request: those are the schema's limits for one report sent. The local report is one file that holds every observation, so a push sends it in parts, one for each 1,000 agents and leads in these runs. The times above are for a Console on the same machine. Over a network, each part adds its round trip.

## How it was measured

The run command does not exist yet, so the measurement does the steps the command will do, with the packages it will call: correlation, the score, finishing the report, and writing JSON and SARIF. The test is `TestRunSize` in `e2e/size_test.go`.

The organization is made up. Each unit is one person with four agents: a personal agent they signed in to through Entra, a Copilot Studio agent, a coding agent on their machine as Fleet lists it, and an agent in a repo. The observations have the shapes those connectors give, and every agent has keys of its own, so none of them merge. One agent in code in five has a high finding.

Not measured here: the time the connectors take to read real sources, the machine scan, the code scan and the Analyzer, and the HTML report.

## Run it yourself

Run one size per process, because peak memory is the peak of the whole process:

```
DISCOVER_RUN_SIZE=100000 go test ./e2e/ -run TestRunSize -count=1 -v -timeout 30m
```

`DISCOVER_RUN_SIZE` is the number of agents, a multiple of 4. The test prints one line with every number in the tables. Without the variable, the test is skipped.
