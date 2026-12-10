# CLAUDE.md

`ikeward` keeps an Ubuntu server on an IKEv2 VPN, and switches a Mac onto one by hand. From the
client profile that hwdsl2's `ikev2setup.sh` makes, it sets up strongSwan, the remote network's
DNS, the routing and, on a server, a watchdog. An operator installs a release with `install.sh`,
and runs it as root. The [README](README.md) and [docs/](docs) say what it does, and how.

## Commands

```sh
make check                    # shellcheck, shfmt, gofmt, go vet, golangci-lint, denycheck, tests
make lint                     # every gate, as CI's lint job runs them (docs/checks.md)
make lint-local               # all but govulncheck, zizmor offline: the lint plugin's lint-tree
make lint-file FILES=a.go     # a file's gates, as the lint plugin runs them after an edit
make vale FILES=README.md     # one gate alone; sizecheck, vale, lychee and rumdl take FILES
make govulncheck              # any other gate alone, on the whole tree, as make lint lists them
make test                     # go test -count=1 ./..., with Vale, gitleaks and shfmt from tools/run
make history                  # gitleaks, profilecheck and denycheck over every ref's history
go run ./tools/denycheck -stdin NAME <FILE   # an employer's terms in a text, by the list
go test -count=1 -run 'TestVersion$' ./cmd/ikeward  # a single test
go test -count=1 ./internal/files -update           # rewrite the files in testdata from Generate
make build VERSION=X.Y.Z      # dist: ikeward-OS-ARCH per platform, ikeward.sha256, install.sh
make notices                  # dist/third-party-notices.txt, as each release publishes it
make integration              # end to end in Docker Compose; needs the modules ci.yml loads
# What ikeward reads of a real profile, no secret; .p12 password from IKEWARD_PROFILE_PASSWORD_FILE
IKEWARD_PROFILE=PATH/NAME go test -count=1 -v -run 'TestIssuedProfile$' ./internal/profile
```

A pull request is ready when `make check` and `make lint` pass and its tests cover what it adds.

## Hard rules

Each rule links where its reason lives: a docs page, a comment or a CI job.

- Tests never touch the host's VPN or network: no unit test runs `swanctl`, `ip`, `nft`,
  `resolvectl`, `systemctl`, `launchctl` or `route`, or opens VICI, netlink or nftables on the
  host. `install.sh`'s tests always install into a temporary directory, never `/usr/local/sbin`
  ([internal/host](internal/host/host.go),
  [the installer's tests](docs/development.md#the-installers-tests)). The one exception is
  `tests/macos`, on CI's ephemeral macOS runner alone
  ([the test on macOS](docs/development.md#the-test-on-macos)).
- `tests/macos/trial.sh` is for a person, as root on a real Mac: no test or job runs it
  ([the trials on a Mac](docs/development.md#the-trials-on-a-mac)).
- What touches the system (files under a root directory, commands, VICI, netlink, nftables, the
  terminal) sits behind a small interface, and unit tests use fakes
  ([internal/host](internal/host/host.go)).
- Integration tests run only in containers, never on the host. Keep the client's image from
  reaching the host's kernel or devices when it gains a package
  ([tests.md](.claude/rules/tests.md),
  [the integration test](docs/development.md#the-integration-test)).
- Only `main` exits: every error carries up to it, and `main` gives the exit status
  ([main.go](cmd/ikeward/main.go), [the watchdog](docs/status.md#the-watchdog)).
- `CGO_ENABLED=0`, for linux/amd64 and linux/arm64, and darwin/arm64, which `make vet` and
  `make golangci-lint` check too (the [Makefile](Makefile)'s `build` and `vet`).
- `make build`'s names, `ikeward-OS-ARCH` and `ikeward.sha256`, change only together with
  `install.sh`, which relies on them. `install.sh` keeps its name, which the README's install
  commands download (the [Makefile](Makefile)'s `build`,
  [release.yml](.github/workflows/release.yml)).
- `make check` and `make lint` fail on any finding, warnings included, in any line of any file
  ([the checks](docs/checks.md)). Two findings pass, as [govulncheck](docs/checks.md#govulncheck)
  and [licenses](docs/checks.md#licenses) say.
- Fix a finding. Only golangci-lint's and ShellCheck's may be justified in place instead, with the
  linter's own comment and a reason: `//nolint:LINTER // reason`, or
  `# shellcheck disable=SCNNNN` below a comment giving the reason. No comment may turn Vale or
  rumdl off. Never lower a severity, add an exclusion or keep a baseline
  ([a finding](docs/checks.md#a-finding)).
- The caps are the `writing` skill's, as `sizecheck`, `vale` and `rumdl` hold them
  ([the gates](docs/checks.md#the-gates),
  [writing](https://github.com/zadykian/toolkit/blob/main/skills/writing/SKILL.md)).
- The shell scripts are POSIX sh, as `make vet` checks.
- `tools/run` pins each tool's version with its four SHA-256 sums, and a bump changes them
  together, from the release's checksums file or GitHub's asset digests ([tools/run](tools/run)).
  govulncheck and go-licenses run through `go run`, at the version the [Makefile](Makefile)
  names, which Go's checksum database pins: go-licenses publishes no binaries.
- The Vale styles in `.vale/styles` are vendored with their licenses; a bump replaces them whole
  ([every file](docs/checks.md#every-file)).
- A workflow's job sets its own `permissions` and `timeout-minutes`, checks out with
  `persist-credentials: false`, and pins each action by its SHA, as
  [ci.yml](.github/workflows/ci.yml)'s jobs do. actionlint and zizmor check the workflows.
- No secret in the repository: no profile, certificate, key or password, and no binary file or
  archive, which gitleaks cannot read. Tests make their own CA and `.p12`, at run time
  ([a client profile](docs/checks.md#a-client-profile),
  [a real profile](docs/development.md#what-ikeward-reads-of-a-profile)).
- The repository is public. No employer's names, hosts, internal addresses or domains anywhere:
  in files, commits, issues and pull requests. Values are made up, as the tests' are
  ([writing.md](.claude/rules/writing.md)). `tools/denycheck`'s list of terms stays outside the
  repository, in the secret `DENYLIST` and `~/.config/ikeward/denylist`. Nothing quotes a term: a
  finding gives its number alone, and a test makes its terms up
  ([an employer's terms](docs/checks.md#an-employers-terms)).

## How changes land

- Pull requests land on `main` by GitHub's merge commits, as the
  [land](https://github.com/zadykian/toolkit/blob/main/skills/land/SKILL.md) skill says. A
  pull request that changes `.github/workflows` lands like any other.
- `/flow:land`, run by hand only, runs denycheck on each pull request before the merge. `main`'s
  ruleset allows the merge method alone, and requires signed commits and branches up to date with
  `main`. It refuses the merge until CI's `check`, `integration`, `lint`, `macos` and `pr-text`
  pass and every conversation is resolved ([pull requests](docs/maintaining.md#pull-requests)).
- Read a fork's pull request by `gh pr diff N`, and never check its branch out where Claude Code
  runs ([a fork's pull request](docs/maintaining.md#a-forks-pull-request)).
- The maintainer pushes the tags: a tag `vX.Y.Z` on `main` publishes a release
  ([releases](docs/maintaining.md#releases)).
- `.claude/settings.json` denies the usual forms of a push to `main` and of a tag's push. A rule
  matches the command as written, so it guards only the forms it names: never push from a local
  `main`.
- The toolkit's `tools/pin` moves zadykian/toolkit's pins, which Dependabot leaves alone
  ([Dependabot](docs/maintaining.md#dependabot)).

## Commits

Commits follow the
[commits](https://github.com/zadykian/toolkit/blob/main/skills/commits/SKILL.md)
skill, and pull requests the
[pull-requests](https://github.com/zadykian/toolkit/blob/main/skills/pull-requests/SKILL.md)
skill, both of `flow`. Each commit passes `make check` and `make lint`.

## Where else to look

- `.claude/rules/`, each loaded with the files it covers: what ikeward adds to the `writing`
  policy, what each document holds, the tests' invariants, and how macOS's files part from
  Linux's.
- The lint plugin's hooks: `make lint-file` after each edit, and `make lint-tree` as a turn ends.
  No gate runs in a tree with a commit that lacks its author's signature, or with gate code unlike
  `HEAD`'s, as `.claude/lint-gates` adds to it
  ([Claude Code's hooks](docs/checks.md#claude-codes-hooks)).
- `/lean:cost` runs by hand only.
