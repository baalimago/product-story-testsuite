# Languages

A language is only an environment: a `Dockerfile` with the toolchain
installed. The agent develops in it, and the service is built and run on it
when graded. Nothing else differs between languages; the task tells the
agent which language to write in, by the image's `psts.language` label, and
leaves every other choice to it.

| Folder | Base image | Task says |
|--------|------------|-----------|
| `go` | `golang:1.27-bookworm` | Go 1.27 |
| `typescript` | `node:24-bookworm` + `typescript@5` | TypeScript (Node.js 24) |
| `rust` | `rust:1-bookworm` | Rust (stable, with cargo) |
| `java` | `maven:3-eclipse-temurin-25` | Java 25 (with Maven) |

Every image also has `git`, `curl` and `ca-certificates`, and its working
directory is `/workspace`. Each comes with the language's usual build tool
(go, npm, cargo, Maven) and nothing else, so no language starts with
libraries the others lack.

`LABEL psts.cache` lists the container paths of the language's dependency
and compile caches (Go's module and build caches, Cargo's registry, Maven's
`~/.m2`, npm's cache). psts mounts a host folder at each one in the agent's
container and in every build, for the whole run, as a developer's machine
keeps them between releases; each run starts with them empty, so runs stay
comparable, and they are deleted at the end. Build output inside the
workspace (`target/`, `node_modules/`) is part of the workspace already.

To add one: a folder with a `Dockerfile` that sets `LABEL psts.language`,
then `psts grade <folder> <harness>`. The image digest is recorded in
`run.json`, so floating tags such as `rust:1` stay traceable.
