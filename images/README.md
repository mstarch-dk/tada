# images/

Container images for the sandboxes of tada (Think, Architect, Develop, Assure).

| Image | What it is |
| --- | --- |
| [`agent`](agent/Dockerfile) | The agent, in `/opt/tada`: `agent-runner`, the server of OpenHands and `tmux` for its terminal. On top of the Go toolchain, so that it also runs by itself |

**How an environment gets the agent:** the image of a repository has the toolchain, `git` and `bash`, and copies the directory:

```dockerfile
COPY --from=<the agent image> /opt/tada /opt/tada
```

It needs glibc, so Alpine does not work. Its programs run as a normal user on a read-only root file system.

**OpenHands comes unchanged** from the published image, which is pinned by digest. The rest of that image stays out: a browser, Docker, an editor, and the command-line tools of other vendors. `make agentrun-test` checks this. `tmux` brings its own libraries, so that it works in any image.

Planned: the images of environments and the `env-builder` image (TASK-12.8).
