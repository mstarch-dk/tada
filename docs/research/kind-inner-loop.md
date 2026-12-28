# Tilt, Skaffold or Make for the loop in kind

Study for TASK-1.11, 2026-12-18. The decision is in [ADR-0013](../adr/0013-four-test-tiers-with-the-inner-loop-on-one-machine.md).

The time from saving a file to the new code answering in the local kind cluster is paid on every edit, so it was measured. The target was under 15 seconds.

## Measurements

Reference machine (WSL2, 16 CPUs, 16.7 GB), 2026-12-18, in the kind cluster with the compose core profile running. The service is `dev/sample`, about 25 lines and only the standard library. A script changed a string in the source and requested the page every 50 ms until it showed the new text. Values are the median of 7 runs.

| Tool and method | Edit to running | Range |
| --- | --- | --- |
| Make: compile on the host, build image, push, roll out | 4.4 s | 3.2 to 4.8 s |
| Make: own script that copies the binary into the pod | 0.9 s | 0.9 s |
| Skaffold 2.26.0: multi-stage Dockerfile | 5.5 s | 5.3 to 6.5 s |
| Skaffold: ko builder | 5.4 s | 4.2 to 5.4 s |
| Skaffold: copies the source, air compiles in the pod | 1.7 s | 1.7 to 1.9 s |
| **Tilt 0.38.0: copies the binary** | **1.2 s** | 1.2 s |
| Compose with air, for comparison | 0.7 s | 0.6 to 0.7 s |

With 40 MB of random data embedded in the binary, to stand in for a real service, Tilt took 2.0 s (5 runs, highest 3.0 s) and the image build with Make 7.0 s. The configuration in this repo gave 1.2 s, the same as the experiment.

| | Make | Skaffold | Tilt |
| --- | --- | --- | --- |
| Reacts to a saved file | no, run it by hand or add a watcher | yes | yes |
| Memory of the tool | none between runs | 105 to 145 MB | 155 to 180 MB |
| CPU of the tool in 30 s without edits | none | under 1 s | under 1 s |
| Image of the sample service | 17 MB | 17 MB; 401 MB with air, because the pod needs the Go toolchain | 17 MB |
| Binary to install | none | 132 MB | 140 MB |
| Install with `go install` | not needed | no, its go.mod has replace directives | no, same reason |
| Setup for one service | a script of about 10 lines, without a watcher, logs or port forwarding | a 15-line file, plus the air image and its configuration for the fast method | a Tiltfile of about 30 lines that further services reuse, plus a small image |
| After the pod is deleted | the copying script leaves the old code of the image | **the old code of the image runs, without a warning** | the current code runs |
| After a compile error or a crash | the next run repairs it | the next edit repairs it | the next edit repairs it |

WSL2 made no difference between the tools. All of them noticed edits on the Linux file system. A checkout under `/mnt/c` was not tried.

## Skaffold and Make

- **Skaffold:** Google archives its repository on 29 January 2027 ([announcement](https://skaffold.dev/docs/)). Its normal loop builds an image for every edit. Copying files is nearly as fast as Tilt, but after a pod restart the old code runs without a warning.
- **Plain Make:** the copying script is the fastest. It is fast because it does nothing else: watching files, logs, port forwarding, several services and the state after a pod restart would all be ours to write.
