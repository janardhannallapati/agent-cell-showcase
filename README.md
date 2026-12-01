# Agent Cell: autonomous coding agents with a security boundary

> **Version:** 1 · **Last updated:** 2026-12-01 IST

The agent cell turns an approved GitHub issue into a reviewed, CI-green pull request with no person
writing the code. Each task runs **Claude Code headless** inside its own **rootless Podman pod** with an
egress firewall. The agent **holds no GitHub credentials**. A separate **review agent** checks the diff
against the spec, CI gets at most **two rounds**, and a merge happens only on a **green verdict** for the
exact head commit.

This repository is the public showcase. The cell itself lives in a private repository. Here you'll find
its architecture, its security design and its results, plus a small Go app (`shorty/`) that the cell works
on in the demo.

**Live demo:** issue [#1](https://github.com/janardhannallapati/agent-cell-showcase/issues/1) became PR [#2](https://github.com/janardhannallapati/agent-cell-showcase/pull/2) in **4 min 39 s for $0.50**: tests written first, review agent found no defects, CI green in round 1, merged through `cell merge`. · **Demo video (2:26):** [watch on YouTube](https://youtu.be/FJHxlKL73OM) · [download the MP4](https://github.com/janardhannallapati/agent-cell-showcase/releases/tag/demo-video-v1)

## In 30 seconds

| | |
|---|---|
| **Problem** | Coding agents are productive, but giving one push access, secrets and an open network is how a prompt-injected issue becomes a supply-chain incident. |
| **Approach** | Treat the agent like untrusted code: jail it, give it no credentials, let only *text* cross back, and put an independent reviewer and CI between it and `main`. |
| **Result** | First production use: 5 tasks (OIDC sign-in, sessions, tenancy, a consent ledger) on a private Go + PostgreSQL platform became 5 merged PRs. Four of them cost **$12.78** together. The fastest went from issue to green PR in **8 minutes**. The review agent caught a **login-CSRF gap** the spec had missed. |

## Architecture

```mermaid
%%{init: {"htmlLabels": false, "flowchart": {"htmlLabels": false}}}%%
flowchart LR
  subgraph Owner["Owner"]
    I["GitHub issue<br/>Goal + Done when"]
    A["cell approve<br/>stores SHA-256 of the spec"]
    M["cell merge<br/>only on green verdict"]
  end

  subgraph Host["VPS · harness (Node 22), transient systemd unit in a capped slice"]
    H["cell run<br/>orchestrator + state file<br/>max 2 CI rounds"]
    W["git worktree<br/>hooks off, symlinks off"]
    S["leak scan<br/>tokens raw/base64,<br/>binaries refused"]
  end

  subgraph Pod["Rootless Podman pod · 2 GB, 2 CPU, 60 min · egress allowlist"]
    C["Claude Code headless<br/>writes tests, then code<br/>runs make ci-quick"]
    DB[("throwaway<br/>Postgres")]
  end

  subgraph Rev["Read-only container"]
    R["Review agent<br/>sees diff + spec only<br/>JSON findings"]
  end

  subgraph GH["GitHub"]
    PR["Pull request<br/>lane label + review"]
    CI["CI gate on GitHub-hosted runners<br/>tests · vuln scan · lane check → verdict"]
  end

  I --> A --> H
  H -- "plain clone of the branch<br/>(no .git shared)" --> C
  C --- DB
  C -- "format-patch: TEXT only" --> S --> W
  W -- "git archive of head" --> R
  R -- findings --> H
  H -- "push + PR<br/>(token lives only here)" --> PR --> CI
  CI -- "red: failed log → round 2" --> H
  CI -- green --> M

  classDef owner fill:#e8f0fe,stroke:#1a73e8,color:#0b1f44
  classDef host fill:#fff4e5,stroke:#e8710a,color:#3b1d00
  classDef jail fill:#fce8e6,stroke:#d93025,color:#3c0a06
  classDef gh fill:#e6f4ea,stroke:#188038,color:#0b2e13
  class I,A,M owner
  class H,W,S host
  class C,DB,R jail
  class PR,CI gh
```

Colours show trust: **blue** is the owner, **orange** is the trusted harness, which holds the GitHub token,
**red** is untrusted (the agent and anything it writes), and **green** is GitHub.

### One task, step by step

```mermaid
sequenceDiagram
  participant O as Owner
  participant H as Harness
  participant P as Agent pod
  participant R as Review agent
  participant G as GitHub CI
  O->>H: cell approve repo#12, then cell run repo#12
  loop at most 2 CI rounds, a fresh pod each round
    H->>P: plain clone of the task branch
    P->>P: tests first, then code, then make ci-quick
    P-->>H: new commits as a text patch
    H->>H: git am (hooks off), scan for tokens and binaries
    H->>R: clean archive + diff + spec
    R-->>H: findings (JSON schema)
    H->>G: push, open/update PR, post review
    G-->>H: gate / verdict for the head commit
  end
  H->>G: still red after round 2: label agent:blocked, post logs
  O->>H: cell merge 34 (refused unless verdict is green)
```

## Security design: what stops a prompt-injected agent

| Threat | Boundary |
|---|---|
| The agent pushes, merges or deletes branches | It has **no GitHub credential at all**. The harness, outside the pod, pushes and opens the PR. |
| The agent plants a git hook or `core.fsmonitor` that runs on the host | **The pod never shares `.git` with the host.** Commits come back as `git format-patch` *text*, made in a separate sandbox and applied with hooks off. |
| The agent sends secrets out | **Egress allowlist** (model API and package proxies only), set atomically with policy DROP. The patch, the review and `BLOCKED.md` are scanned for token values, raw or base64, before anything leaves. |
| The agent hides something in a binary | Binary files in a patch are refused, because they can't be scanned or reviewed. |
| The agent steers its own reviewer | The reviewer reads a clean `git archive` of the pushed commit, with no project settings or hooks, and never sees the writer's transcript. |
| The spec is edited after approval | `cell run` refuses if the issue text's SHA-256 differs from the approved one. |
| The agent weakens database rules to pass a test | Setup SQL is read from the base commit, the agent's role isn't a superuser, and the admin password is random per pod. |
| The agent lowers its own risk lane | The lane check runs the checker *from the base commit*, and a label can only raise the lane. CI, build and agent-rule files are always `risky`. |
| Agent code runs in CI | Agent PRs run on **GitHub-hosted runners with no secrets**, and the harness token has no Workflows permission. |
| Runaway cost or loops | `--max-turns`, `--max-budget-usd`, a 60-minute wall clock, a cap of two CI rounds, and no timer: every run is started by a person. |

**For a Java developer:** the harness is a `ThreadPoolExecutor` whose workers are processes in jails. The
spec is the `Runnable`, and the PR is the `Future`. The patch boundary is parsing untrusted JSON into a DTO
rather than deserialising an untrusted object graph. The round cap is a `RetryTemplate` with
`maxAttempts = 2`.

## Change lanes

Every PR carries a `lane:` label: `fast` (docs, tests), `standard` (app code) or `risky` (CI, build,
migrations, auth, payments, agent rules). CI works out the *minimum* lane from the changed paths
([`.factory/lanes.default.toml`](.factory/lanes.default.toml)) and fails a label below it. Risky merges
need the owner to type `--risky` explicitly.

## Results from the first real project

| Task | Rounds | Cost | What happened |
|---|---|---|---|
| Terms ledger + tenant region | 1 | not recorded | Issue to green PR in 8 min (writer 4 min 20 s, review 1.5 min, CI 2 min). The reviewer found CI was skipping the new tests. |
| OIDC client | 2 | $2.40 | Round 1 red on a real dependency advisory, and round 2 upgraded it. Found a harness bug (two CI runs in one second), now fixed. |
| Sessions + routes | 2 | $4.38 | **The review agent blocked the PR on missing login-CSRF protection**, which the spec had missed. It was fixed and re-reviewed, not bypassed. |
| Memberships + tenant switcher | 2 | $2.57 | Round 1 red on a Semgrep rule (a direct response write), and round 2 fixed it. |
| Terms gate, notices, consent | 1 | $3.43 | Green first time. |

The harness has 107 unit tests covering merge refusals, the round cap, leak scans, lock takeover and
signal handling.

## Run the demo app

```bash
make ci-quick                 # gofmt, go vet, go test -race
go run ./cmd/shorty           # POST /links {"url": "..."}  ->  GET /r/{code}
```

## Stack

Claude Code (headless, `--json-schema` reviews), Claude Opus · Node 22 harness · rootless Podman with an
iptables egress allowlist · systemd transient units with cgroup delegation · GitHub Actions · Go 1.27 ·
PostgreSQL · Python lane checker.

Built by Janardhan Nallapati.
