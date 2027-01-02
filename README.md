[![Pull Request Quality Gate](https://github.com/PaulChristophel/agartha/actions/workflows/ci.yaml/badge.svg)](https://github.com/PaulChristophel/agartha/actions/workflows/ci.yaml)
[![Prepare and Publish Releases](https://github.com/PaulChristophel/agartha/actions/workflows/release.yml/badge.svg?branch=master)](https://github.com/PaulChristophel/agartha/actions/workflows/release.yml)

# Agartha

Agartha is a web interface for [Salt](https://github.com/saltstack/salt). It shows jobs, returns, events, minions and keys, runs Salt commands and Ansible playbooks, and can take over the work of Ansible Tower or AWX, also for devices without a Salt minion.

## Features

**Salt**

- **Jobs, returns and events:** filter them by function, arguments and any value in their data, read their output and retry a job on the minions where it failed.
- **Minions and keys:** grains, pillar, conformity with the highstate, and the keys of minions.
- **Run commands:** a form for Salt's functions, runners and wheels.
- **[States and pillar](#states-and-pillar):** read what is in the `file_roots` and `pillar_roots` of the master, and write states and pillar of your own in Agartha.
- **Dashboard:** a page of cards for [what needs attention](#dashboard), which each user can arrange.

**Automation**

- **Playbooks:** run Ansible playbooks on minions, from the Salt master or from a runner. Edit them in Agartha or [follow a Git repository](#following-a-git-repository).
- **[Device lists](#devices-without-a-minion):** manage devices that can't run a Salt minion, over SSH. Lists can be typed in, imported, filled by Ansible's inventory plugins or chosen by a filter.
- **Saved jobs:** keep commands and playbook runs, and ask for values with [surveys](#surveys).
- **[Schedules and webhooks](#schedules-and-notifications):** start jobs at set times or after a push to Git, and send notifications by email, Teams, Slack or webhook.
- **[Rollouts](#rollouts):** run jobs one after another or side by side, with conditions and approvals.
- **[Credentials](#credentials):** SSH keys, logins, tokens and kinds of your own, never shown again once they are saved.

**Access**

- **[Authorization](#authorization):** Salt decides who may run and read what.
- **[Teams](#teams):** share jobs, playbooks, inventories and credentials.
- **Sign-in:** local accounts, LDAP, CAS or OpenID Connect, and [API tokens](#api-tokens) for scripts.
- **[Administration](#administration):** users, settings and an audit log, which can be [forwarded](#forwarding-the-audit-log).

## Table of Contents

- [Installation from source](#installation-from-source)
- [Container images](#container-images)
- [Usage](#usage)
- [Authorization](#authorization)
- [Releases](#releases)
- [Contributing](#contributing)
- [License](#license)

## Installation from source

To get started with Agartha, follow these steps:

1. Clone the repository:

```bash
git clone https://github.com/PaulChristophel/agartha.git
cd agartha
```

2. Install dependencies:

```bash
make configure
```

3. Configure environment variables:

   Copy [config.example.yaml](./config.example.yaml) into the root directory of the application as `config.yaml` and update the necessary values.

4. Run the application:

```bash
ENV=debug make migrate
ENV=debug make run
```

## Validation

Run the backend tests and frontend validation before submitting changes:

```bash
env GOCACHE=/tmp/agartha-gocache go test ./...
pnpm --dir web lint
pnpm --dir web build
```

### End-to-end test

```bash
make test-e2e
```

This starts Agartha with PostgreSQL, a Salt master with salt-api and a minion with Ansible in containers, and checks through Agartha's API that a Salt command returns its result, that a playbook gets a stored credential without the secret showing up anywhere, and that a scheduled job starts by itself. It starts with the last release, saves things there and updates it, and checks that they are all still there and work. During a change freeze, a schedule, a webhook, an API token and a rollout have to wait for its end, while a job started by hand runs. A push to a repository on Forgejo starts jobs, whose results have to show at the commit. It also stops Agartha in the middle of a rollout, which has to go on afterwards without leaving out or repeating a step, also if it was just giving a job to Salt or if salt-api stops before it answers. Another rollout has to survive a restart of the Salt master, salt-api and PostgreSQL. Then it uses the web pages in a browser: it opens every page of the menu, signs in and out, runs a command and approves a rollout. The quality gate runs it too, for pull requests and releases.

- It needs Podman with a compose provider (`podman-compose` or `docker-compose`), Go, Node.js, pnpm, curl and OpenSSL. It takes about eight minutes, and some minutes more the first time, when it builds the image with Salt and Ansible and downloads the browser.
- The containers, networks, volumes and passwords are made for each run and removed at the end. The test doesn't read `config.yaml`. Only the images stay, to make the next run faster.
- If it fails, it prints the last lines of each container's log, without the passwords and tokens. Screenshots of the pages that failed are in `web/test-results`, and in the artifacts of the quality gate.
- The last release is the image `docker.io/pcm0/agartha:latest`. `AGARTHA_E2E_RELEASE=0.68.0 make test-e2e` updates from another one. What to save there is in [e2e/update_test.go](e2e/update_test.go); only use what that release has.
- The browser tests are in [web/e2e](web/e2e) and use [Playwright](https://playwright.dev). The Salt master and the database are real there too, so a test can check what a minion returns.
- The versions of Salt, Ansible and Python are at the top of the stages in [docker-compose/e2e/podmanfile](docker-compose/e2e/podmanfile). The nightly update doesn't change them.

## Container images

`glibc.podmanfile` and `musl.podmanfile` hold everything that the images need. Their first stage, `toolchain`, installs Go, Node.js, pnpm, golangci-lint and swag in the versions at the top of the files, and the compose files use it for development. `images.json` lists the images that a release publishes.

```bash
podman build --file glibc.podmanfile --target debian --build-arg ENV=debug --tag agartha:test .
```

## Nightly dependency release

Each night, `.github/workflows/nightly.yaml` updates the Go modules, the frontend packages and the tool versions in the podmanfiles, and runs the pull request quality gate on the result, including the [vulnerability scans](#vulnerability-scans). If it passes, the update goes to `master` and is released as the next patch version, without anyone having to do anything. The release pull request is left open if `master` also has other unreleased commits.

Updates stay within the version ranges in `web/package.json`, the Go minor version, and the Node.js and pnpm major versions. Move to a newer line by hand. Dependabot updates the actions in the workflows, because they are not part of the nightly update. If the tests fail, `master` does not change, and the update stays on the `nightly/dependencies` branch until the next night. To try it without a release, start the workflow by hand with **release** off.

The workflow pushes to `master` with its own token. A branch rule that requires pull requests or status checks on `master` would block it.

## Vulnerability scans

Pull requests and a daily run on `master` look for known vulnerabilities. The summary of the run lists everything they find, but only what someone can fix fails a check:

| Scan | Fails for |
| --- | --- |
| Go code, with govulncheck | vulnerable functions that Agartha calls, if a fixed version exists |
| Frontend packages, with `pnpm audit` | high and critical ones in packages that ship to browsers, if a fixed version exists |
| Images, with Grype | high and critical ones in packages of the distribution, if it has published a fix |

- Debian alone has more than a hundred high and critical entries without a fix. If they failed the checks, no pull request could be merged.
- A new vulnerability with a fix does stop all pull requests. Usually the nightly release brings the fix; start it by hand if you don't want to wait.
- If you can't take a fix yet, add the ID and the reason to `.github/vulnerability-exceptions.txt`.
- A release scans its images but only reports, because its version is tagged by then and may itself be the fix.

To scan locally, install [govulncheck](https://go.dev/doc/security/vuln/) and run:

```bash
.github/scripts/scan-vulnerabilities.sh go
```

```bash
.github/scripts/scan-vulnerabilities.sh web
```

## Database migrations

Agartha now uses [golang-migrate](https://github.com/golang-migrate/migrate) to manage database objects such as views, triggers, and materialized views. Running `agartha migrate` (or `make migrate` from source) applies any pending SQL files stored under `server/db/migrations`. To add a new migration, create a matching pair of files following the `NNNN_description.up.sql` / `NNNN_description.down.sql` naming pattern in that directory and commit them alongside your feature. The server doesn't do that when it starts, so run `agartha migrate` with the new version before you start it after an update.

## Usage

Once the application is running, open your web browser and navigate to http://localhost:8080 to access the Agartha interface. Log in with your credentials and start managing your Salt jobs and minions.

The **Help** page in the app has guides for users: getting started, coming from Ansible Tower, devices without Salt, and permissions. Their texts are in [web/src/help](web/src/help). The sections below go into more detail, also for administrators.

### Dashboard

The dashboard has cards for what needs attention: rollout steps that wait for an approval, recent failures, the next scheduled runs, accepted minions without recent returns, devices that the last playbook failed on, playbooks and device lists that failed to sync, the latest audit entries (superusers only) and API tokens that expire within a week. Each user can hide cards and change their order with **Arrange**; the choice is stored in the `dashboard` field of their preferences (`GET` and `PUT /api/v1/preferences`).

The cards use these read-only endpoints, which need permission to read Salt data and show only what the user may see:

- `POST /api/v1/dashboard/quiet_minions` takes the accepted minion IDs and returns those without a return in the last days.
- `GET /api/v1/dashboard/devices` returns devices in trouble, grouped by device list.
- `GET /api/v1/dashboard/sync_problems` returns playbooks and device lists whose last sync failed.

### Schedules and notifications

Saved jobs hold a command or a playbook run. Their owner can schedule them on the Schedules page, once or repeatedly.

- Agartha starts scheduled jobs itself through the Salt API, so it must be running at the time. A job that is more than 10 minutes late, or whose previous run hasn't finished, is skipped and listed as missed. Several Agartha servers can share a database; each job starts only once.
- Jobs run as their owner, with the Salt permissions that the owner has at that time. Agartha signs in to Salt for each run and stores no password for it. This needs `salt.auth: agartha`, the eauth module that checks the tokens in Agartha's database.
- Users can only schedule their own saved jobs, and only follow the latest version of their own playbooks. Otherwise someone else could change what runs with their permissions.
- The time limit decides when missing results count as a failure. It doesn't stop the job.
- The list of runs is kept for 90 days.

Notifications can go to email, Teams, Slack and other webhooks. Set them up in the `notifications` section of the configuration, see `config.example.yaml`. Messages name the job, the result and the minions, but never include output.

- A schedule says whom to tell about the runs that it starts, also those after a webhook.
- A saved job has a setting of its own under **Notify**, for runs that someone starts by hand or with an API token: never, which is the default, after a failure, or after every run. No run is reported twice.
- **My email address** is that of the schedule's owner, or of whoever started the run.
- Agartha starts the commands of jobs with notifications itself, because it has to follow them. Without notifications, **Run** passes a command straight to Salt, and it shows only among Salt's jobs.
- The steps of a rollout don't report anything themselves. The rollout does, also when a step waits for an approval.

Agartha can also tell a channel about problems with minions: those that returned nothing for some days, those that no longer conform with their highstate, keys that wait to be accepted, and functions that fail far more often than in the two weeks before. Choose the channel in the `alerts` section or on the Administration page. Each problem is told about once, and again only if it comes back. `GET /api/v1/alerts` lists all of these problems as they are now, for monitoring systems, even without a channel.

The tables with Salt's jobs, returns and events grow all the time, unless Salt deletes old rows itself (`keep_jobs_seconds`). The Administration page shows their sizes under **Status**. Agartha can delete what is older than some days, with the settings in the `cleanup` section or on the same page. It is off by default. The latest highstate of each minion always stays, because conformity is about that one. The database user of Agartha needs the right to delete from these tables.

The **Functions** page shows how often functions ran and failed per day. Agartha counts the returns every 15 minutes and keeps the counts for two years, so they outlast the returns. The first count covers all returns that are still there.

### Limits for runs

Runs may overlap unless you say otherwise. There are two limits:

- **A saved job**, also a rollout, has the setting **If another run hasn't finished**: start the new run anyway, let it wait, or don't start it. It counts for all runs of the job, whoever starts them.
- **A device list** has **Playbooks at once**. While its runner works on that many playbooks, for whatever lists, more playbooks on this list wait. Two lists can share a runner with different limits. Single commands on devices, connection tests and inventory plugins don't count.

A run that waits is **queued**. The Saved jobs page lists the queued runs that you can cancel: your own, and those of jobs that you own or may edit.

- Runs get their turn in the order in which they were started. The queue is in the database, so it survives restarts, and several Agartha servers start each run only once.
- Agartha signs in to Salt again when it is a run's turn, with the permissions that the user has then. It doesn't store the Salt session of the browser. So queued runs need `salt.auth: agartha`, as schedules do. Credentials are delivered only then, too.
- A queued run keeps the command, the devices and the version of the playbook from when someone started it. Those of schedules look them up when they start.
- Time limits don't count while a run waits. After 24 hours in the queue, it fails.
- A schedule whose previous run hasn't finished, or is still queued, lists the next one as missed, as before. If only another run of the job is in the way, its run waits, or is missed if the job doesn't want to wait.
- Steps of a rollout wait for other runs of their jobs, even if those would refuse to start. A rollout that waits for an approval hasn't finished, so other runs of it wait too.
- `POST /api/v1/runs` answers with the state `queued`, or with the status 409 if the job refuses. After a 409, the same `Idempotency-Key` can be used again.

### Change freezes

A change freeze is a time in which Agartha starts nothing on its own. Superusers plan them under **Administration → Change freezes**: once, such as over the holidays, or again and again, such as on weekdays from 06:00 for 16 hours. To get maintenance windows, freeze the time between them.

- Runs by schedules, webhooks and API tokens **wait for the end** of the freeze or **don't start**, as the freeze says. If several are on, one that lets nothing start wins.
- Runs that wait are [queued](#limits-for-runs) and start as soon as the freeze ends, even if that is in the middle of the day. Each schedule queues one run at most; its next ones are listed as missed. The 24 hours that runs may wait in the queue only count from the end of the freeze.
- Runs that don't start are listed as missed. Requests with API tokens get the status 409. Nobody is notified about runs that are missed because of a freeze.
- Rollouts pause before their next step, whatever the freeze says about runs, and their time limits pause too.
- What someone starts by hand during the freeze runs, and so do all steps of a rollout that someone starts then. The pages show that a freeze is on. Salt's own schedules on minions, commands outside Agartha and what is already running aren't affected either.
- Superusers can exempt saved jobs, such as checks that change nothing. An exempt rollout takes its steps along. Whoever can edit such a job decides what it does during the freeze.
- `GET /api/v1/freezes` lists the freezes and whether they are on. Changes count within 10 seconds, also for runs that wait already, and are in the audit log.

### Webhooks

A schedule can start its job after a push or a new tag in Git instead of at a time. Choose **After a push or tag in Git** under **Repeat**. After saving, Agartha shows an address and a secret for the Git server. GitHub, GitLab, Gitea and Forgejo work.

- The Git server must be able to send `POST` requests to `/hooks/` on Agartha. Requests without the right secret are refused.
- A pattern can limit the branches or tags, such as `main` or `release/*`.
- Answers to the job's survey can use `{{ commit }}`, `{{ branch }}`, `{{ tag }}` and `{{ repository }}`. Webhooks whose names have characters that a shell could act on are refused.
- The job runs as the owner of the schedule. Anyone who can push to the branch can start it, so choose jobs and patterns with that in mind. If the previous run hasn't finished, the webhook is skipped and listed as missed. The job itself can have [limits](#limits-for-runs) as well.
- Secrets are derived from `http.secret`. If that changes, make new secrets by editing the schedules.

#### Reporting results to Git

A schedule that a webhook starts can mark the commit on GitHub, GitLab, Gitea or Forgejo, with a link to the run. Turn on **Report the result to Git** in the schedule. On GitHub, such a mark can be a required check for pull requests from the same repository.

- Enter the address of the repository, and choose a **Git access token** from the Credentials page that may write commit statuses. On GitHub, a fine-grained token needs the repository permission **Commit statuses** with write access. On Gitea and Forgejo, the token needs the scope `write:repository`. Use another token than for reading playbooks, so that neither can do more than it has to.
- The host must be in `playbooks.import_hosts`, and Agartha must reach it with HTTPS. The token only goes to the repository in the schedule, never to an address that a webhook names, and never to Salt or minions. Webhooks of other repositories start the job, but report nothing.
- **Check access** finds out whether the token can read the repository. Whether it may write statuses only shows at the first report.
- While the job is queued or runs, the commit is pending. Runs that are missed, such as during a [change freeze](#change-freezes) that lets nothing start, show as an error, or as canceled on GitLab. A rollout reports once as a whole.
- If several runs are about the same commit and have the same label, the newest one that wasn't missed counts. To replace a failed mark, let the Git server send the webhook again. **Run now** and retries report nothing.
- Everyone who can see the repository sees the label, which is `agartha/` and the name of the job unless you choose another, as well as the result, how many minions it concerns, and the link, if `notifications.url` is set. The names of minions and the output stay in Agartha.
- If the Git server doesn't answer, Agartha tries again for up to 24 hours after the end of the run. The runs of the schedule show why a report failed.

### States and pillar

The pages **States** and **Pillar** have two parts.

#### What the Salt master has

**On the Salt master** lists the files in the `file_roots` or `pillar_roots`, and shows those that are text, without a way to change them. Agartha asks salt-api for them with the Salt session of the user, so Salt decides who may do that:

- States need the wheel functions `file_roots.list_roots` and `file_roots.read`, and pillar needs `pillar_roots.list_roots` and `pillar_roots.read`, below `@wheel` in `external_auth`. Pillar files also need the right to read the pillar of all minions in Agartha, see [Restricting pillar](#restricting-pillar).
- What Salt gets in other ways, such as `gitfs` and `git_pillar`, isn't listed. Neither are folders behind symbolic links and what is in `.git`. Files over 1 MB aren't shown.
- **Salt puts the result of each wheel function on its event bus and in its job cache.** If the master stores events or jobs in the database, each pillar file that someone opens ends up there as plain text, and so does the list of files. Agartha hides the results of `pillar_roots.read` from users who may not read all pillar, but it is better not to store them. Add this to the master configuration and restart the master:

  ```yaml
  event_return_blacklist:
    - salt/wheel/*/ret
  wheelclient_returns: false
  ```

  Wheel functions that run in the background from the Run page then no longer show their results in Agartha.

#### States and pillar written in Agartha

Under **Written in Agartha**, users write states, with the files that those use, and pillar. As with playbooks, each change of the files is a new version, and they can be shared with everyone or with teams. Salt gets the latest version of those with **Offer to the Salt master** turned on, once the master is set up:

- For states, put [extras/fileserver/agartha.py](extras/fileserver/agartha.py) in `<extension_modules>/fileserver/`, and add it to the file servers:

  ```yaml
  fileserver_backend:
    - roots
    - agartha
  ```

- For states that are part of the highstate of chosen minions, also put [extras/tops/agartha.py](extras/tops/agartha.py) in `<extension_modules>/tops/`, and turn it on:

  ```yaml
  master_tops:
    agartha: true
  ```

- For pillar, use the current [extras/pillar/agartha.py](extras/pillar/agartha.py), which also delivers [credentials](#credentials), and turn on `written_pillar`:

  ```yaml
  ext_pillar:
    - agartha:
        written_pillar: true
  ```

- All of them need psycopg2 or psycopg 3, and the pillar module also needs cryptography. They find Agartha's database as described [below](#credentials). The master's database user needs SELECT on `salt_trees` and `salt_tree_versions`, which Agartha creates when it is updated. Restart the master afterwards.

How Salt uses them:

- The states named `web` are in `salt://agartha_states/web/`, and `state.apply agartha_states.web` applies their `init.sls`. A `top.sls` of yours can name them too. Users can't put anything outside that folder, so they can't add a top file or custom modules.
- **All minions can read the states and their files**, as with everything on Salt's file server. Offering states without minions applies them nowhere, but a change reaches whatever already uses them, such as your top files. Whoever may edit them decides what they do there.
- **Part of the highstate of** adds the states to the highstate of the minions that match any of these [targets](#choosing-minions-for-states-and-pillar), besides what your `top.sls` says. Agartha never changes that file. They then also run with each scheduled highstate, so users can only choose minions on which Salt lets them run `state.apply`, and superusers need that permission too. So does everyone who changes the files of such states, for all of their minions. Agartha checks this when someone saves. The states stay when that user loses the permission later.
- Each set of states is in one environment (`saltenv`), `base` by default. Different environments can have states with the same name, for example to try them in `dev` before `prod`, and **Copy to another environment** makes a copy. An environment doesn't have to be in your `file_roots`, because this fileserver adds it. Limit the names with `salt.state_environments`, such as `[base, dev, prod]`, which goes for pillar too.
- `state.apply agartha_states.web saltenv=dev` applies states of another environment. A highstate takes the states of all environments that are chosen for the minion, unless the minion has a `saltenv` of its own or the command names one. Then it only takes those of that one.
- As with all states, `salt-ssh` and the runner `state.orchestrate` render templates on the master. Only use states with them whose authors you trust with the master.
- Files don't have to be text. One may have up to 2 MB, and all files of a version 10 MB, or 5 MB compressed.
- The pillar named `web` is in `agartha_pillar:web`, so it can't replace any other pillar. It is plain YAML of up to 64 KB, because templates would run on the master.
- Each pillar is in one environment too, which works like those of `pillar_roots`. A minion with a `pillarenv` only gets the pillar of that environment. Others get that of all environments. If several have the same name, they are merged as `pillar_source_merging_strategy` says, and `base` yields to the others. With `none`, these minions only get `base`. An environment doesn't have to be in your `pillar_roots`. As with those, minions choose their `pillarenv` themselves, so an environment doesn't keep pillar from a minion that a target covers.
- Users choose the minions for pillar with the same [targets](#choosing-minions-for-states-and-pillar), and can only add those that their Salt permissions cover.
- **Pillar written in Agartha isn't encrypted in the database.** Passwords belong in [credentials](#credentials).
- The master keeps states in `<cachedir>/agartha_states` and pillar in `<cachedir>/agartha_pillar`. It only gets those from the database whose checksum changed, and goes on with what it has while the database is down. It looks for changed states every 10 seconds, or as `agartha.states_interval` says.
- A name stays with its owner after they delete the states or pillar, because top files may still have it. Only a superuser can take it over.

#### Choosing minions for states and pillar

Each target is a [compound matcher](https://docs.saltproject.io/en/latest/topics/targeting/compound.html) of Salt, and a minion that matches any of them gets the states or pillar. **Match by** adds the prefix:

| Match by | Example |
| --- | --- |
| ID or pattern | `web*` |
| List of IDs | `L@web1,db1` |
| ID (regular expression) | `E@web\d+\.(dev\|qa\|prod)\.loc` |
| Grain | `G@os:Ubuntu` |
| Grain (regular expression) | `P@os:(RedHat\|Fedora\|CentOS)` |
| Pillar | `I@pdata:foobar` |
| Pillar (regular expression) | `J@pdata:^(foo\|bar)$` |
| Subnet or IP address | `S@192.168.1.0/24` |
| Nodegroup | `N@group1` |
| Range cluster | `R@%foo.bar` |
| Compound | `G@os:Ubuntu and ( web* or L@db1,db2 ) and not web3` |

- The Salt master evaluates them, with its own `nodegroups`. Range clusters need the Python package `seco.range` on the master. Another delimiter than `:` works as in Salt, such as `G|@os|Ubuntu`.
- A matcher ends at a space, so `?` stands for one, as in `G@osfullname:Red?Hat`. Agartha puts it there.
- [Inventories](#inventories) with a Salt target can be chosen as well, but not lists of devices.
- **Minions set their own grains, so a minion can claim any.** Don't choose the minions for confidential pillar by grain or subnet.
- For pillar, `I@` and `J@` see the pillar from `pillar_roots` and from what is before `agartha` in `ext_pillar`.
- Agartha checks targets against the user's Salt permissions when someone saves. It takes single minions that the permissions cover, a target that is exactly one of those in the permissions, and that narrowed down with `and`, such as `web* and G@os:Ubuntu` for someone with `web*`. Everything else needs the permission for all minions, because only Salt knows which minions match.
- If an inventory changes, the states and pillar follow if the Salt permissions of whoever changed it cover the new target. Otherwise they keep the old target, and their page says so until someone with the permission saves them again. They also keep the last target of a deleted inventory.

### Following a Git repository

A playbook can follow a branch or tag of a Git repository instead of being edited in Agartha. Choose **Follow a Git repository…** on the page of a playbook, or on that of a new one, then **Look up**, and pick the playbook in it.

- Agartha looks for new commits every 15 minutes, or as `playbooks.sync_interval` says, and when someone presses **Sync now**. Files that changed become a new version, which shows its commit. Changes outside the chosen folder don't.
- The host of the repository must be in `playbooks.import_hosts`. Add your own Git server there, with the port if its address has one, such as `git.example.com:8443`. Agartha has to reach it on that port.
- Private repositories need a **Git access token** from the Credentials page that may read the repository.
- SSH addresses work too, such as `git@git.example.com:team/plays.git` or `ssh://git@git.example.com:7999/team/plays.git`. An entry without a port in `playbooks.import_hosts` allows port 22 for SSH; other ports need an entry like `git.example.com:7999`. Add an **SSH private key** without a passphrase on the Credentials page, and its public key to the repository as a read-only deploy key.
- When you look up an SSH address, compare the fingerprint of the server with the one that its operator publishes. Agartha trusts that key from then on, and refuses the server if it shows another one. Choose **Change…** and look the repository up again after the server got a new key.
- The versions belong to the user who set this up. Updates stop with an error if that user is deactivated, may no longer change the playbook, or may no longer use the token or key.
- Whoever can push to the branch decides what the playbook does, also in scheduled jobs that use its latest version. Name a fixed version in the job to prevent that.
- The contents can't be edited in Agartha until you choose **Stop following**, which keeps all versions.
- Submodules and symbolic links are left out, and the branch may need at most 50 MB.

### Mirrors for Ansible

Machines that can't reach the internet need mirrors of Ansible Galaxy and PyPI. Set their addresses on the Administration page, or in the configuration:

- `playbooks.galaxy_server` is an Ansible Galaxy server. The roles and collections in the `requirements.yml` of projects come from there, wherever the playbook runs. Requirements that name a Git repository or another address aren't affected.
- `playbooks.pip_index` is a Python package index. **Install Ansible** uses it on minions and runners.

The machines that install from the mirrors have to reach them and trust their certificates; Agartha itself doesn't connect to them. The addresses must use `https` and can't hold a user or password, because they show in Salt's jobs. If one is empty, the configuration of Ansible or pip on each machine decides, as before.

### Inventories

An inventory is a target with a name, such as `web*` or a list of minions. Create them on the Inventories page, and choose **inventory** as the target type on the Run page, in playbook runs and in the steps of rollouts. On the command line of a saved job, write `salt --inventory 'Web servers' state.apply`.

- Jobs that use an inventory follow its changes. A rollout that already started keeps the targets it started with.
- Inventories grant no access. Salt's permissions still decide who can run what where.
- Inventories can be shared with everyone or with [teams](#teams). Scheduled jobs may only use the owner's own ones, because someone else could otherwise choose where they run.
- Jobs whose inventory was deleted don't run.
- An inventory can hold Ansible variables for its minions, and put minions into Ansible groups by their IDs, such as `web*`, with variables of their own. Playbooks that run on the inventory get them, on each minion as well as from the Salt master. Variables of a run win over those of a group, and those win over those of the inventory. Retries and rollout steps on a part of the minions keep them. Salt commands ignore them.
- Everyone who can use an inventory sees its variables, and Salt keeps them in its job history, so passwords belong in credentials.

### Devices without a minion

Ansible can manage what can't run a Salt minion, such as Raspberry Pis, network gear or small Linux boards. Agartha doesn't connect to such devices itself, and neither does the Salt master. A **runner** does: an ordinary Salt minion with Ansible and network access to the devices.

1. Set up a Linux machine or container with a Salt minion and Ansible near the devices. It also needs the OpenSSH client and, with ansible-core before 2.19, `sshpass` for sign-ins with a password. With `ansible-core` instead of the package `ansible`, install the collection `ansible.posix` in `/usr/share/ansible/collections`. **Check runner** on the page of a device list shows the versions on the runner and what it lacks.
2. On the Inventories page, choose **New device list**. Enter the minion ID of the runner and add the devices, or import an Ansible inventory (INI, YAML or JSON), such as one from Ansible Tower. Passwords aren't imported. If the inventory names files with SSH keys, choose whether to use keys from Credentials instead or to keep the paths, because the files are on the runner.
3. Create a credential for the sign-in: an SSH private key, or a **Device login** with a user, a password and optionally another password for sudo.
4. **Test connection** shows which devices the runner reaches, and the fingerprints of their SSH keys. Trust the keys, and test again.
5. Run a playbook with **From a runner, on devices**. This also works in saved jobs, schedules, webhooks and rollouts. **Limit** takes an Ansible host pattern to use only some of the devices.

Good to know:

- Ansible refuses devices whose SSH key isn't trusted, or that show another key than the trusted one, and sends them no password. It also trusts the keys in `/etc/ssh/ssh_known_hosts` on the runner. The variable `ansible_host_key_checking: false` turns the check off for a device or group.
- Users need Salt's permission for `test.ping` and `cmd.run_all` on the runner. With credentials they also need `saltutil.refresh_pillar`, `state.single` and `file.remove` there.
- Whoever may run commands on a runner can read the credentials that are used on it. Give every group its own runner, so that groups can't reach each other's devices.
- A run can use up to five SSH keys, and the runner offers all of them to each device. If the credentials have different users, set the users on the devices or groups. A user in the device list always wins.
- Most Ansible modules need Python on the device. The `raw` module works without it. Ansible prefers a newer Python such as `python3.12`, then the one that comes with Salt if the device has it, then `/usr/bin/python3`. This also holds for playbooks on minions. The variable `ansible_python_interpreter` names another one. With Salt's Python, modules that need Python packages of the system, such as `dnf` on RHEL 8, may not work, and `pip` installs into Salt's Python unless it gets an `executable` or a `virtualenv`.
- Boards without SSH, such as an Arduino, are updated through the computer that they are connected to. Add that computer as a device, or use `hosts: localhost` for boards connected to the runner.
- A device list can follow an Ansible inventory in a Git repository, with **Follow a Git repository…** on its page. Addresses, credentials and updates work as they do for [playbooks](#following-a-git-repository).
  - Agartha reads the inventory file and the folders `group_vars` and `host_vars` next to it. It leaves out passwords and what Ansible Vault encrypted, and doesn't run inventory scripts or plugins.
  - The devices can only be changed in Git then. The runner, the trusted SSH keys and the sharing stay in Agartha. A device keeps its trusted keys unless its address changes, and new ones have to be trusted before playbooks can use them.
  - Whoever can push to the branch decides which devices playbooks run on, also scheduled ones.
- An inventory plugin of Ansible can fill a device list, see [below](#filling-device-lists-from-another-system).
- Everyone who can use a device list sees its addresses and variables, so passwords belong in credentials.
- A runner can have several versions of Ansible, see [below](#several-versions-of-ansible).
- A **smart list** chooses its devices from other device lists with a filter on names, groups, variables and gathered facts, each time it is used, among the lists that the user may use. Each source list becomes a group `list_<name>` with that list's variables. `POST /api/v1/inventories/smart` tries a filter.
- **Run a command** on a device list runs one Ansible module on its devices, as the `ansible` command does, from the list's runner (`POST /api/v1/runs/adhoc`). Salt has to let the user run `cmd.run_all` on the runner, as for playbooks from it.
- After each playbook, every run keeps Ansible's recap for each host: ok, changed, failed, unreachable, skipped, rescued and ignored. For device lists, Agartha also keeps how the last playbook went on each device and the facts that `gather_facts` or `setup` found there, without the shell's environment and without what `set_fact` sets. The device list shows both under **Last playbook**; `GET /api/v1/inventories/{id}/statuses` returns them.

### Several versions of Ansible

Agartha is tested with ansible-core 2.16 and the current version. Versions from 2.13 on may work too; older ones don't, because Agartha can't read their results. New versions of Ansible no longer manage hosts with an old Python, such as the 3.6 of RHEL 8, which ansible-core 2.16 still does.

A runner can keep other versions next to its default one, each in a Python environment in `/opt/agartha/ansible/<name>`:

- **Another Ansible version** on the page of a device list installs one there, named after its version, such as `2.16`. This needs Salt's permission for `cmd.run_all` on the runner, and a Python that the version supports, with its `venv` module: Python 3.10 to 3.12 for ansible-core 2.16. Installing it again updates it. Playbooks that are running keep the one before.
- You can also make an environment yourself, for example with more Python packages: `python3.12 -m venv /opt/agartha/ansible/network`, then install `ansible` with its `pip`. Agartha never changes those.
- Enter the name as **Ansible environment** when you run or save a playbook or run a command on devices, or as `environment` in the API. If the runner lacks it, the run fails and names those that it has. **Check runner** lists them with their versions.
- Without a name, runs use the Ansible on the runner's path, as connection tests and inventory plugins always do.
- Runs on minions or from the Salt master can't choose a version. They use the one installed there.

### Filling device lists from another system

**Fill from another system…** on the page of a device list runs an [inventory plugin](https://docs.ansible.com/ansible/latest/plugins/inventory.html) of Ansible, as Tower does for its dynamic inventories. There are plugins for NetBox, VMware, Proxmox, Amazon, Azure, Google Cloud, Foreman and many more, and one that scans a network with nmap.

1. The plugin runs on a runner, not in Agartha, so only the runner needs access to the other system. It also needs the plugin and the Python packages that the plugin names in its documentation. The Ansible package that Agartha installs has the common plugins, but not all of their Python packages.
2. Start with an example, or paste the configuration that you use with Ansible or Tower. It is YAML and names the plugin.
3. Put secrets in a credential of the kind **Secret variables**, named like the environment variables that the plugin reads, such as `NETBOX_TOKEN` or `VMWARE_PASSWORD`. Everyone who can use the list sees the configuration, so Agartha refuses passwords and tokens in it.
4. **Look up** shows what the plugin finds. **Follow** stores it, and Agartha runs the plugin again as often as you choose, but not more often than `playbooks.sync_interval`.

Good to know:

- Agartha runs the plugin with the Salt permissions and credentials of whoever set it up. They need Salt's permission for `test.ping` and `cmd.run_all` on the runner, and with credentials also for `saltutil.refresh_pillar`, `state.single` and `file.remove`.
- The devices can only be changed in the other system then. A device keeps its trusted SSH keys unless its address changes, and new ones have to be trusted before playbooks can use them.
- A list never becomes empty: if the plugin fails or finds nothing, the devices stay, and the page of the list shows why.
- Passwords are left out, and so are values with `{{` or `{%`. Ansible would run those as templates on the runner, and anyone who can write a comment in the other system could have written them.
- A list holds at most 2000 devices and 1 MB. **Variables to keep** leaves out what playbooks don't need.
- Whoever can change entries in the other system decides which devices playbooks run on, also scheduled ones.

### Options of playbook runs

Playbooks from the Salt master or a runner take the number of **forks** (how many hosts Ansible works on at once) and the **verbosity** of the output. **Show what changed in files** lists those lines in the job, including any passwords in them.

Minions that don't answer are left out, and the run fails. Two options change that:

- **Restart them with salt-ssh first** (`restart_silent`), for playbooks on each minion or from the Salt master, runs `service.restart salt-minion` through salt-ssh and waits up to 90 seconds for the minions. Salt checks the user's permission for `service.restart` there. The master needs the OpenSSH client, `ssh` in `netapi_enable_clients`, and a roster with the minions. Salt's own `cache` roster takes their addresses from the master's cache of grains:

  ```yaml
  roster:
    - cache
    # and the rosters already in use
  netapi_enable_clients:
    - ssh
    # and the clients already in use
  ```

  The key of salt-ssh, `/etc/salt/pki/master/ssh/salt-ssh.rsa` by default, must be authorized on the minions. With `roster: cache`, salt-ssh can reach every minion that has that key, for everyone whom Salt allows the function there.
- **Reach them over SSH instead** (`ssh_fallback`), only for playbooks from the Salt master, lets Ansible connect to these minions with SSH. It uses the SSH key and user of the run's credential, or else the SSH configuration of the user that runs the master, and connects to the minion ID. If that is no name in DNS, give the master a `Host` entry with the address in its SSH configuration. Don't set `ansible_host` for it, because the connections through Salt would take it for the minion ID.

Both check host keys as usual, so the master's `known_hosts` needs the keys of the minions. The result of the run, the history of saved jobs and schedules, and the API (`recovered`) name the minions that were restarted or are reached over SSH, and say why a restart failed.

### Rollouts

A rollout is a saved job that runs other saved jobs one after another. Create one with **New rollout** on the Saved jobs page. A step starts only if the one before succeeded on all its minions; otherwise the rollout ends and the steps after it don't run. To try a change on a few minions first, use the same job in two steps and give the first one another target.

- The steps show as a graph, which you can edit like Tower's workflow visualizer: click a step to change it, click its **+** to add a step that runs if it succeeds, fails or ends, drag the **+** onto another step to make that one wait for it, and click a line to change or remove it. Agartha puts steps in an order that fits and refuses circles. **List** shows the steps one below another instead.
- **Starts** gives a step other conditions: the success, the failure or just the end of one or more earlier steps, or the start of the rollout. Steps whose conditions are met run at the same time. With several conditions, choose whether all of them are needed or one is enough. The page draws the order once steps branch.
- A step whose conditions can't be met any more doesn't run, and neither do the steps that need it. The other branches go on.
- A rollout fails if a step failed, unless another step ran because of that failure, such as one that rolls back. A step that runs in any case, such as cleaning up, doesn't change the result. Tower counts such a step as handling the failure; Agartha doesn't, so that failures aren't missed.
- Playbooks can pass values on, as in Tower. If a playbook sets a variable with `set_stats`, the steps that follow it get the value if they run a playbook whose saved job asks for that variable in its survey. It wins over the answer in the step, but not over the survey of the rollout. The value must fit the question. The step fails if minions or devices set different values in the same task, or if the value has a template in it. Commands don't get values.
- A step can wait some minutes after the one before, and has its own time limit. A minion that doesn't answer in time, for example because it is down, makes the step fail.
- A step can also wait until someone approves it on the page of the rollout. Whoever started the rollout can do that, and so can the owner of the saved job, teams that may edit it, and superusers. The Saved jobs page lists the rollouts that wait for you. The step runs with the rights of whoever started the rollout. Time limits pause meanwhile. A step waits for its approval as long as its approval time limit says, at most and by default 7 days; then it counts as failed, so that steps that follow its failure start, and a late approval is refused. Agartha tells the channels of the schedule, or those of the saved job if someone started the rollout, unless these notify nobody.
- **Someone other than whoever started the rollout must approve it** asks for a second person. Whoever started the rollout then can't approve that step, not even as the owner of the saved job, as a member of a team that may edit it, or as a superuser, but can still stop the rollout. The owner of the schedule counts as the starter of scheduled rollouts and those that webhooks start, whoever pushed the commit, and the owner of the token counts for API tokens. Know its limits:
  - Whoever may edit the rollout can turn the option off and start it then. Whoever may use it can save a copy without the option. The option is read when the rollout starts, so this doesn't change rollouts that already run. The audit log shows who changed the saved job.
  - It holds back the step, not the saved job that the step runs. Whoever may use that job can also run it on its own.
  - Someone else has to be able to approve: the owner, a member of a team that may edit the rollout, or a superuser. Otherwise the step fails once its approval time limit is over. The dialog warns if the rollout isn't shared with a team that may edit it, but it doesn't check whether that team has other members.
- The survey of a rollout goes to every step whose job asks for the same variable, so all steps can deploy the same version.
- Jobs and playbooks are read when the rollout starts. Later changes don't reach a rollout that is already running.
- The page of a rollout shows how far it is. **Stop** keeps the remaining steps from starting, but doesn't end the one that runs. Rollouts go on after Agartha restarts. If Agartha dies while it gives a job to Salt, it finds out a few minutes later whether Salt has the job and then follows it. If salt-api stops before it answers, Agartha looks for the job right away, for up to two minutes. It can't for jobs on the Salt master, batches and salt-ssh: those count as failed, and the message says that they may have run. A run of salt-ssh still links to its job if Salt recorded it.
- Steps run with the Salt permissions that the user has at that time. Agartha signs in to Salt for each of them, so rollouts need `salt.auth: agartha`, as schedules do.
- Rollouts can be scheduled, shared and started with API tokens like other saved jobs. Scheduled ones may only use the owner's own jobs.

### Export and import

**Export** on the Saved jobs, Playbooks and Inventories pages saves a YAML file with the chosen things and everything that they need. **Import file** adds them to another Agartha, or changes what you have there under the same names. It shows what would happen first, and stores either everything or nothing.

- Things refer to each other by name, so names must be unique in a file. Files are easy to read, compare and keep in Git.
- Credentials are only named. Create them with the same names before the import. Passwords in commands or variables are written out, so keep them in credentials instead.
- What you import belongs to you and isn't shared at first. What you change that way stays shared as it was.
- A changed playbook becomes a new version. If a job is fixed to an older version, the file holds that one too. Its number can be a different one after the import.
- Projects are written out file by file.
- The limits of jobs and runners are part of the file.
- A job keeps its notifications if the other Agartha has channels with the same names. If it doesn't, the import says so.
- **Import file** also reads what `awx export` writes for Ansible Tower and AWX. Inventories become device lists of the runner that you enter, and job templates become saved jobs. They use the playbooks here that follow the same file and branch in Git, and the credentials of the same names. What Agartha can't take over is listed with the reason and left out, and the rest is stored. Import the file again after you added what was missing.
- Schedules, webhooks and teams aren't part of the file. API tokens can't import.

### Surveys

A saved job can ask questions each time it runs. Edit the job and choose **Ask for values when it runs…**. Each question has a variable name, a type (text, several lines, whole number, number, one or several of a list), and can be required, have a default, and limits.

- For commands, each answer replaces `{{ variable }}` in the target, the arguments and the keyword arguments. An argument that is only a placeholder takes the answer's type, so `{{ count }}` becomes a number.
- For playbooks, the answers become playbook variables. They can also fill in the target.
- Schedules store their own answers; unanswered questions use their defaults at each run.
- Agartha checks every answer on the server, whoever sends it.

### Retrying failed minions

When a job didn't succeed everywhere, its job page has a button such as **Retry on 1 failed and 4 without a return…**. It asks first, and can leave out the minions that sent no return, because they may still be running the job. Then it starts the exact same command again, targeting only the chosen minions as a list. The Run and Saved jobs pages show a similar button under results that came back with failures, such as state runs with a failed state. Playbooks that Agartha started run again with the same version and options. For playbooks on the Salt master, the retry targets the hosts that failed or that Ansible couldn't reach.

### Teams

Saved jobs, rollouts, playbooks, inventories and credentials can be shared with a team instead of everyone. Superusers create teams on the Teams page. The admins of a team can change it and its members.

People become members in two ways:

- **By hand.** They can be added once they signed in to Agartha.
- **Through an LDAP group,** named by its common name or its distinguished name. Agartha reads the groups that a user is directly in (`memberOf`) at each sign-in, so changes in the directory count from the next one. Users of CAS and OpenID Connect are looked up in the directory by their username if `ldap` is configured.

**Add from Salt** on the Teams page lists the groups in Salt's `external_auth`, such as `web-admins%`, that have no team yet, and creates teams for those that a superuser chooses. After that, they are teams like any other: they don't change when `external_auth` does. Agartha asks Salt's own runner `config.get` for them, with the superuser's Salt permissions, such as `@runner`. The list shows what each group may run in Salt, and so does **Salt permissions** next to each team, for superusers. Everyone finds their own permissions under **Preferences → What I can run**.

Each team gets a role for what is shared with it:

- **Can use** lets its members see and run it.
- **Can use and edit** also lets them change it. Only the owner and superusers can delete it or change with whom it is shared. Teams can only use credentials, not edit them.

**Runs** on the Saved jobs page shows who ran a job and with what result. Teams see the runs of the saved jobs that are shared with them, including the answers to surveys, but not the names of minions that Salt doesn't let them manage. Teams with the edit role can also approve the steps of rollouts and stop them, but members can't approve a step that needs someone else if they started the rollout. Commands that people start by hand are only on the Jobs page. Runs from before version 0.42 only show there if they were rollouts.

Sharing grants no access to minions. Whoever runs a job still needs Salt's permission for it, and jobs use the credentials and inventories that this person may use.

#### Letting teams run commands

Agartha can decide who is in some groups of Salt's `external_auth`, so that people who don't administer Salt can hand out access within limits. Whoever administers Salt defines what such a group may run. Its name must start with `agartha/`:

```yaml
external_auth:
  agartha:
    'agartha/web-restarts%':
      - 'web*':
        - service.restart
        - state.apply
```

A superuser then gives the group to a team, under **Salt permissions** on the Teams page. Everyone in the team gets these permissions, on top of those from `external_auth` for their name and LDAP groups. The admins of the team choose its members and LDAP groups, and so who can run these commands.

- Without groups that start with `agartha/`, nothing changes. LDAP groups with such names don't count, and neither do the names of teams.
- Superusers can put themselves in any team. Leave out what they must not have, such as `@runner`, `@wheel` and `.*`.
- New permissions count from the next sign-in. Agartha signs out members who lose some. A Salt token that someone copied elsewhere keeps its permissions until it expires (`token_expire` of the master), and API tokens can read what their owner saw at the last sign-in.
- Salt checks the LDAP groups again at each sign-in, also for schedules. Someone who left an LDAP group doesn't get the permissions of its teams any more.
- Users still have to be in the directory that the master asks.
- If the master can't read the teams, users keep what they have through `external_auth` and LDAP. The master's log tells why.

This needs the current [extras/auth/agartha.py](extras/auth/agartha.py) on the master. It needs psycopg2 or psycopg 3, and connects with the settings in `returner.pgupsert`, or through a `pg_pool` utility module if the master has one and `master_job_cache` is `pg_pool`. The database user needs SELECT on `auth_user`, `user_settings`, `team_members`, `team_groups`, `team_salt_groups` and `directory_groups`. Update Agartha before the module, because it creates the table `team_salt_groups`.

Schedules, webhooks and API tokens run with the rights of one user, so nobody else may slip in changes. If someone other than the owner changes what a job runs or the target, variables or groups of an inventory, it only runs by hand until the owner saves it again. The same goes for the latest version of a playbook, for which the job can also name a fixed version.

### API tokens

Scripts, such as deployment pipelines, can start saved jobs with an API token. Create one under **Preferences → API tokens**; it's shown only once. Agartha stores only its hash, and the audit log names the token for everything that it does.

```bash
curl -X POST https://agartha.example.com/api/v1/runs \
  -H "Authorization: Bearer $AGARTHA_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"saved_job_id": 12, "answers": {"version": "1.4.2"}}'
curl "https://agartha.example.com/api/v1/runs/<id>?wait=50" -H "Authorization: Bearer $AGARTHA_TOKEN"
```

With `wait`, the answer comes once the run ended, or after that many seconds (60 at most). Ask again while `finished_at` is null.

To follow a run instead, `GET /api/v1/runs/<id>/stream` sends it as a server-sent event whenever it changes, until it ended. `curl -N` shows them as they come. Streams end after 10 minutes at the latest; connect again to go on. A proxy in front of Agartha must not buffer or cut off these answers.

To repeat a request safely after a timeout, send a header such as `Idempotency-Key: deploy-4711` with the POST. The same request with the same key returns the run that it started before instead of starting another.

- A token for running jobs can only list saved jobs and schedules, start them, and follow runs and jobs. It can be limited to chosen saved jobs, and then can't use schedules.
- A token that only reads can't start anything. It gets minions with their grains, returns, conformity, open problems, jobs, runs, saved jobs and schedules, as far as its owner may see them. It only gets the pillar of minions if **Include pillar** was ticked, because pillar often holds secrets. Returns can still show pillar if a job printed it, such as `pillar.items`; `salt.restrict_pillar` [hides the most common ones](#restricting-pillar). Tokens from version 0.63.0 can't read pillar anymore; create a new one if a script needs it.
- A token for chosen actions is for services that manage minions. See [Tokens for service accounts](#tokens-for-service-accounts).
- Every other request is refused: tokens never reach credentials, events, settings, users or other tokens.
- Jobs run as the token's owner, with the Salt permissions that the owner has at that time, as scheduled jobs do. This also needs `salt.auth: agartha`.
- How long tokens last is set in the `api_tokens` section of the configuration: `max_days` (365 unless set; 0 allows tokens that never expire) and `default_days`, the lifetime the page suggests. Users pick any lifetime up to the limit. Tokens older than `max_days` stop working, even if they were created while the limit was higher.
- Revoking a token, or deactivating or deleting its owner, stops it at once. Superusers can see and revoke everyone's tokens.

#### Tokens for service accounts

A service that only cleans up minions, for example, needs neither a password nor an exemption from [two-factor sign-in](#two-factor-sign-in). Give it a token that can **Only do chosen actions**:

| Action | API | The owner needs in Salt |
| --- | --- | --- |
| `key.list` | `GET /api/v1/salt_keys/minion_keys` | `@wheel`: `key.list_all` |
| `key.accept`, `key.reject`, `key.delete` | `POST /api/v1/salt_keys/minion_keys/accept`, `reject` or `delete` | `@wheel`: the same name |
| `cache.read` | `GET /api/v1/salt_cache` and single entries | `@runner`: `cache.fetch` |
| `cache.delete` | `DELETE /api/v1/salt_cache/…` | `@runner`: `cache.flush` |

- The token needs the action, and its owner the permission. Superusers and staff need no permission from Salt, as everywhere in Agartha, so a service account shouldn't be one.
- `cache.read` opens the grains and pillar of all minions. `cache.delete` only reaches entries of minions, and no shared bank such as `grains` as a whole.
- The raw keys, which include those of the master, and writing to the cache stay closed.
- Agartha asks Salt for the owner's permissions again when they are older than 15 minutes, so nobody has to sign in after a change. This needs `salt.auth: agartha`. If Salt refuses the owner, the token gets 403, and if Salt can't be reached, 503.

To move a service from its password to a token:

1. Let the account sign in to Agartha once, if it never did, and switch on **Service account** for it under **Administration → Users**.
2. As a superuser, create the token under **Preferences → API tokens**, with the account under **For**. The account can also create its own.
3. Let the service send `Authorization: Bearer agt_…` with each request, instead of signing in.
4. Once that works, switch on **API tokens only** for the account. It can't sign in any more then, and its sessions end. Salt tokens that Salt issued before keep working until they expire (`token_expire` of the master).

Superusers can also create tokens that **Run and follow chosen jobs** for service accounts. They can choose the account's own saved jobs and those that are shared with it. The jobs run with the Salt permissions of the account, not those of the superuser.

To replace a token, create the new one first. Both work until you revoke the old one.

### Credentials

The **Credentials** page stores secrets for playbooks: secret variables, Ansible Vault passwords, SSH private keys and Git access tokens. Agartha encrypts them, never shows them again, and lets their owner share them for use (not for reading). Playbook runs, saved jobs and schedules pick the ones they need.

Salt keeps the arguments of every job in its job cache and event log, so secrets can't be job arguments. Instead Agartha hands them to the run's minions through the pillar:

1. Agartha stores the run's secrets in `credential_deliveries` for at most 15 minutes, for the targeted minions only. They are encrypted with `credentials.delivery_key`, which only Agartha and the Salt master have.
2. The `agartha` ext_pillar module on the master decrypts them and gives each minion its deliveries, and nothing to other minions. Minions never have the key.
3. Agartha refreshes the minions' pillar, writes the secrets to files with `file.managed contents_pillar=…` (mode 0600, in a 0700 folder), deletes the delivery and refreshes the pillar again.
4. Ansible gets the files: `--vault-password-file`, `--private-key` and `--extra-vars @file`. When the run ends, Agartha removes the folder.

Runs on the Salt master read their delivery straight from the database, decrypt it and delete it.

Playbooks see secret variables like other variables, and they win over variables with the same name. An SSH key's file is in `agartha_ssh_key_file`, for tasks such as `git`, and its user in `agartha_ssh_user`, for plays that connect through SSH (`remote_user: "{{ agartha_ssh_user }}"`). A Git token sets the variable that the credential names, and `<name>_username` if it has a username. A run can use one vault password and one SSH key; keys with a passphrase aren't supported.

Superusers can define more kinds on the Administration page, under **Credential types**. A type lists the fields that its credentials hold, secret or not, and puts their values into variables of the playbook, environment variables of `ansible-playbook` (only in runs from the master or a runner) and files whose paths go into variables, with templates such as `Bearer {{ token }}`. `GET /api/v1/credential-types` lists them; superusers change them with POST, PUT and DELETE.

Instead of storing a secret, a credential can refer to one in HashiCorp Vault, 1Password, AWS Secrets Manager or Azure Key Vault. Agartha then reads it whenever a run or a Git repository needs it, and doesn't store it:

1. List the hosts of the stores in `credentials.store_hosts`, with the port if the address has one. Agartha has to reach them over HTTPS and trust their certificates.
2. Create a credential of the kind **Sign-in to HashiCorp Vault**, **Sign-in to 1Password**, **Sign-in to AWS Secrets Manager** or **Sign-in to Azure Key Vault**. Agartha tries it out before saving it.
   - HashiCorp Vault (or OpenBao) takes an AppRole or a token. Prefer an AppRole: Agartha signs in for each use and revokes the token afterwards, while a token expires at some point, because Agartha doesn't renew it. Its policy needs `read` on the secrets.
   - 1Password takes a service account, whose sign-in address such as `example.1password.com` goes in `store_hosts`, or a Connect server with its address.
   - AWS Secrets Manager takes the region and an access key of an IAM user whose policy allows `secretsmanager:GetSecretValue` on the secrets, plus `kms:Decrypt` for those encrypted with a key of your own. Allow `secretsmanager.<region>.amazonaws.com` in `store_hosts`, or enter another endpoint, such as a VPC endpoint, and allow that.
   - Azure Key Vault takes the address of one vault, such as `https://team.vault.azure.net`, and a service principal: tenant ID, client ID and client secret. Give it the role **Key Vault Secrets User** on the vault, or an access policy that allows getting secrets. Allow both the vault and the sign-in host in `store_hosts`: `login.microsoftonline.com`, or `login.microsoftonline.us` and `login.chinacloudapi.cn` in the government and China clouds.
   - Agartha talks to AWS and Azure over HTTPS itself, without their SDKs.
3. In another credential, choose it under **Secret** and enter where the secret is: `path#field` in the key/value engines of HashiCorp Vault, such as `secret/web/db#password`, `op://vault/item/field` in 1Password, the name or ARN of a secret in AWS, such as `web/db`, or the name of a secret in Azure, such as `web-db` or `web-db/<version>`. In AWS and Azure, `#key` picks one value of a secret that is a JSON object, such as `web/db#password`.

Whoever may use such a credential needs no access to the store; its owner does. Whoever may use the sign-in itself can refer to everything that it may read, so share it carefully and give each group its own. Runs fail if the store can't be reached. 1Password limits how often a service account may read, and each automatic look at a private Git repository counts.

To turn the store on:

- Set `credentials.key` in the configuration of Agartha to 32 random bytes in base64, such as from `openssl rand -base64 32`. Losing the key loses the stored secrets, so [back it up](#backup-and-restore). [Changing it](#changing-the-main-key) takes a few steps. The apps of [two-factor sign-in](#two-factor-sign-in) depend on it too.
- Set `credentials.delivery_key` to a different key, made the same way. This one can be changed at any time, in Agartha and on the master together.
- On the Salt master, put [extras/pillar/agartha.py](extras/pillar/agartha.py) in `<extension_modules>/pillar/`, add it to the master configuration and restart the master:

  ```yaml
  ext_pillar:
    - agartha: {}
  agartha.delivery_key: <the same as credentials.delivery_key>
  ```

  It needs cryptography, and psycopg2 or psycopg 3, on the master. It finds Agartha's database in the master configuration under `agartha.db.*` (`host`, `port`, `user`, `password`, `dbname`, `sslmode`, `sslrootcert`), or else in the settings of `pg_pool`, `returner.pgupsert` or `returner.pgjsonb_upsert`, in that order. With `pg_pool` as `cache` or `master_job_cache`, it uses the connection pool of the `pg_pool` utility module, if the master has it, unless `agartha.db.host` is set. The master's database user needs SELECT and DELETE on `credential_deliveries`.
- Salt caches each minion's compiled pillar: in the `pillar` bank since Salt 3008, and in `minions/<id>` before. Use a cache module that leaves `agartha_credentials` out of both, such as the `pgjsonb` module in [extras/cache](extras/cache/pgjsonb.py). With another cache, the credentials stay in the master's cache until the next pillar refresh, which Agartha starts right after writing the files.
- Users who run playbooks with credentials need `state.single`, `saltutil.refresh_pillar` and `file.remove` on the minions, besides what playbooks need already.

#### Changing the main key

`credentials.key` encrypts the secrets of the stored credentials and of the authenticator apps for [two-factor sign-in](#two-factor-sign-in), and nothing else. While you change it, Agartha also accepts the key from before:

1. Make a new key with `openssl rand -base64 32`. Set `credentials.key` to it and `credentials.old_key` to the key from before, and restart all Agartha servers. They encrypt with the new key and decrypt with both.
2. Once all servers have restarted, run `agartha reencrypt` once, with the same configuration, such as in the container of one of them. It encrypts what still needs the old key with the new one. Agartha can stay in use.
3. When it says that the database doesn't need `credentials.old_key` any more, empty that and restart the servers. Keep the old key as long as you keep backups from before.

- If it is interrupted, run it again. Each secret changes on its own, so nothing is lost, and running it several times or on several servers does no harm.
- It lists the credentials and second factors that neither key decrypts, leaves them as they are and ends with an error. Usually `credentials.old_key` isn't the key that they were encrypted with. Set the right one and run it again.
- If the right key is lost, enter the secrets of those credentials again. For the second factors, a superuser resets them under **Administration → Users**. One that was never finished goes away when its user sets it up again, or when you [delete its row](#two-factor-sign-in).
- Codes for signing in work the whole time, with either key. Don't empty `credentials.old_key` early: codes fail for everyone whose second factor still needs it, and only recovery codes work.
- Agartha also checks this when it starts. Its log says whether credentials or second factors still need the old key, and names those that can't be decrypted.
- With several servers, those that haven't restarted yet in step 1 can't use credentials that someone saves on the others, or take the codes of apps that someone sets up there. To avoid even that, first restart all of them with `credentials.key` as it was and the new key as `credentials.old_key`, and then follow the steps above.
- If someone else may have got hold of the old key, also change the secrets themselves where they are used. A new key doesn't protect copies of the database from before.

### salt-ssh and device lists

Superusers can offer a device list to salt-ssh, so that the Salt master reaches its devices by their names without listing them in a roster file too. The master needs the roster module in [extras/roster/agartha.py](extras/roster/agartha.py):

- Put it in `<extension_modules>/roster/` and add it to the master configuration, next to the rosters already in use:

  ```yaml
  roster:
    - agartha
    - flat
  netapi_enable_clients:
    - ssh
    # and the clients already in use
  ```

- It needs psycopg2 on the master and finds Agartha's database like the ext_pillar above. The master's database user needs SELECT on `inventories`.
- salt-ssh gets each device's name, address, port and user. It signs in as `roster_defaults` and its own SSH key say, and checks host keys in its own `known_hosts`; Agartha's credentials and trusted keys are not used.
- Devices named like an accepted minion key are left out. Salt combines all rosters in the list, so keep names in only one of them.
- Salt records what salt-ssh runs in the `master_job_cache`, so its jobs are on the Jobs page. It stores all returns of salt-ssh without a result of their own, which most returners take for a failure. Agartha looks into the returns instead, also into those from before.
- With Salt 3008, salt-ssh needs a `cache` in a database, such as the `pgjsonb` module in [extras/cache](extras/cache/pgjsonb.py). With the default `cache: localfs`, salt-api looks for the tokens of salt-ssh in another folder than the master stores them in, and refuses each command with `Authentication failure of type "token" occurred`.
- Restart salt-api after changing `netapi_enable_clients`, which needs [other clients](#clients-that-salt-api-must-allow) too. The roster module itself reads the database on every salt-ssh call.

### Salt and Ansible versions

The dashboard shows the versions of Salt and of the Ansible on the master. A master can record them when it starts, in its cache:

```sh
salt=$(python3 -c 'import salt.version; print(salt.version.__version__)')
ansible=$(ansible-playbook --version 2>/dev/null | sed -n 's/^ansible-playbook \(\[core \)\{0,1\}\([0-9][^] ]*\).*/\2/p')
salt-run cache.store agartha/versions "$(hostname)" "{\"salt\": \"$salt\", \"ansible\": \"$ansible\"}"
```

Run it after the master starts, for example from a startup hook, with the master's Python and the Ansible that its runs use. Remove the entry when the master stops: `salt-run cache.flush agartha/versions "$(hostname)"`. If the master's cache is in Agartha's database (the `salt_cache` table), Agartha reads the entry of the master that started last. Otherwise, it asks Salt the first time someone opens the dashboard and keeps the answer for an hour.

### Connecting to salt-api

Agartha's server sends sign-ins, commands from the browser, scheduled jobs, runs and the check on the Administration page to the salt-api at `salt.url`. With `https`, it verifies the certificate. If salt-api has a certificate from your own CA or a self-signed one, make the server trust it: add it to the system's certificates, or point the environment variable `SSL_CERT_FILE` or `SSL_CERT_DIR` to it (on Linux). `SSL_CERT_FILE` replaces the system's list, so that file also needs the CAs of the other services that Agartha connects to.

`salt.insecure: true` turns the verification off instead, for all of these connections. They are still encrypted, but anyone who can get between Agartha and salt-api can pose as salt-api. They can then read and change the sign-ins, the Salt tokens, the commands with their arguments and the results, and use the tokens to run commands with the permissions of their users. Only use it for tests or on a network that you trust. The setting is off by default, and doesn't affect connections to anything else, such as LDAP, single sign-on, Git servers, secret stores and webhooks, or how browsers reach `salt.external_url`.

The server connects to `salt.url` directly: it uses no proxy from the environment and doesn't follow redirects. The status on the Administration page reports a redirect as a problem, because commands would fail.

#### Clients that salt-api must allow

Since version 3006, Salt refuses all clients of salt-api that `netapi_enable_clients` in the configuration of the master doesn't list. Agartha uses these:

```yaml
netapi_enable_clients:
  - local
  - local_async
  - local_batch
  - runner
  - runner_async
  - wheel
  - wheel_async
  # Only if you use salt-ssh
  # - ssh
```

| Client | What needs it |
| --- | --- |
| `local`, `local_async` | commands, saved jobs, schedules, rollouts and playbooks |
| `local_batch` | commands that run on some minions at a time |
| `runner`, `runner_async` | playbooks from the Salt master, runners on the Run page, the versions on the dashboard and **Add from Salt** on the Teams page |
| `wheel` | [the files of the master](#what-the-salt-master-has), and the keys of minions, also for the cards **Keys** and **Quiet minions** on the dashboard. Agartha only lists them without it if Salt keeps its keys in the database |
| `wheel_async` | wheel functions that run in the background from the Run page |
| `ssh` | commands with [salt-ssh](#salt-ssh-and-device-lists), and [restarting minions](#options-of-playbook-runs) that don't answer |

- If you leave one out, what needs it fails, and the message names the client that is missing.
- Leave out what you don't use, as [Salt recommends](https://docs.saltproject.io/en/latest/topics/netapi/netapi-enable-clients.html).
- This only opens the way. Salt still decides with `external_auth` what each user may run.
- Restart salt-api after a change.

## Authorization

Authenticated, active users can request a Salt eauth token. Salt authorizes commands from the user's LDAP group memberships and the generated `external_auth` configuration; the unused `is_staff` column is not an authorization boundary. Superusers continue to bypass LDAP group validation.

Local authentication validates passwords stored in `auth_user`; the former demonstration credentials are not accepted. LDAP identities are taken from the authenticated directory entry, and CAS identities are taken from a successful CAS service-validation assertion.

After `auth.max_failed_sign_ins` wrong passwords (5 by default) for a local or LDAP name, further attempts have to wait: one more is allowed each minute, and the count fades. Nobody is locked out for good, sessions and API tokens keep working, and the attempts are in the audit log. Set `http.trusted_proxies` if a proxy is in front of Agartha. Then someone who guesses passwords from one address doesn't keep the owner of the name from signing in from another, and addresses that try many names have to wait too. Each server counts on its own and forgets at a restart.

### Two-factor sign-in

Local and LDAP accounts can need a code from an authenticator app (TOTP) besides the password. CAS and OpenID Connect never ask for one here, because the sign-in service can do that itself.

- **Before anyone can use it,** set `credentials.key` and `credentials.delivery_key` (see [Credentials](#credentials)). The key encrypts the secrets of the apps. If you lose it, codes stop working, but recovery codes and resets still do. To change it, follow [these steps](#changing-the-main-key).
- Everyone can turn it on under **Preferences → Two-factor sign-in**, which shows ten recovery codes once. Each works one time in place of a code.
- `auth.require_two_factor` says who must have it: `off` (the default), `superusers`, which includes staff, or `all`. Superusers can change it on the administration page. Whoever needs it and has none sets it up at the next sign-in, right after the password. So until then, the password alone is enough to do that. Sessions that are open go on until they end, after 8 hours at most.
- **Service accounts** that sign in with a password through `/auth/token` get the same answer as before unless you choose `all`. Before you do, switch on **Service account** for them under **Administration → Users**. Superusers and staff can't be service accounts, and a second factor that is on counts for them too. [API tokens](#api-tokens) never need a code. A service that only manages keys or the cache can [use one](#tokens-for-service-accounts) instead of its password.
- After 5 wrong codes in a row, the next try has to wait: a minute at first, up to an hour. The database counts them, so this holds for all servers. Recovery codes work meanwhile.
- Turning it on or off or resetting it ends all other sessions of the account. Salt tokens that Salt issued before keep working until they expire (`token_expire` of the master).
- The audit log has an entry of its own for a right password without a code. If its owner didn't sign in then, someone else knows the password.

Scripts can send the code along: `POST /auth/token` takes it as `code`. Without it, the answer is 401 with `"two_factor": "code"`, or `"setup"` if the account must set it up first.

**Someone lost their phone and the recovery codes:** a superuser resets them under **Administration → Users**. If that is the only superuser, delete the row in the database:

```sql
DELETE FROM user_two_factor WHERE user_id = (SELECT id FROM auth_user WHERE username = 'admin');
```

**What it doesn't cover:** Salt itself. If users can reach salt-api and the master also has other `external_auth` modules, such as `ldap`, a password alone still works there. And if you go back to a release before this feature, Agartha ignores the second factor.

### What users can read

Agartha shows users the minions that their Salt permissions let them run something on:

- `web*: [test.*]` opens the grains, pillar, conformity, jobs and results of the matching minions. A function without a target, such as `test.ping`, or the target `*` opens all, unless you [restrict minions](#restricting-minions).
- The runners that show such data count too: `@runner` opens everything and `@jobs` all jobs and results.
- Events need access to all minions and jobs. So does the raw Salt cache, unless Salt's [permissions for the cache](#permissions-for-salts-cache) open it. Salt's `tokens` and `master_keys` cache banks are never shown.
- Salt stores the token of the user and the master's publisher key with each job. Agartha never shows them, but they stay in Salt's `jids` table.
- Superusers and staff see everything.
- Targets can combine names, globs, `L@` lists and `E@` regular expressions with `and`, `or`, `not` and parentheses. Other matchers, such as `G@` or `ldap(...)`, still work for running commands but open nothing for reading; the server log names them.

Playbooks can run from the Salt master only for users who may run any command both there (`@runner` or `salt.cmd`) and on all minions (`.*` or `cmd.*`), because the master controls every minion. This decides what Agartha offers. Salt itself accepts `salt.cmd` from everyone who is granted it, so grant it only to people who may control all minions.

Permissions are read at sign-in, so changes in Salt apply from the next one.

#### Restricting minions

Many sites let everyone run `test.ping` everywhere, which by default also lets everyone see all minions with their grains, jobs and results. Set `salt.restrict_minions: true` (or `AGARTHA_SALT_RESTRICT_MINIONS=true`) to only open minions on which users may run more than that:

- Functions of the modules `test` and `sys` don't count, whether they are granted for some minions or for all. With `test.*` and `web*: [state.apply]`, a user only sees `web*`.
- Every other function counts, including `grains.get` and your own modules. So does a rule that allows others too, such as `.*` or `test.ping|state.apply`, and one that Agartha can't read.
- Runners such as `@jobs` count as before. Superusers and staff still see everything, and API tokens see what their owner does.
- Users can still run what Salt allows. They get the answer when they wait for it, but if they can't see any of its minions, they can't open the job or its results later. That also applies to jobs that run in the background.

#### Permissions for Salt's cache

The API for Salt's raw cache (`/api/v1/salt_cache` and `/api/v2/salt_cache`) asks for Salt's own permissions for the runner functions that do the same:

| To do this | Users need | Or |
| --- | --- | --- |
| Delete from the cache | `cache.flush` | |
| Write to the cache | `cache.store` | |
| Read the cache | `cache.fetch` | access to all minions and jobs, and to all pillar |

- `@cache` and `@runner` include all of them. Someone with only `cache.store` can write, but not delete. Rules that only allow certain arguments don't count.
- These permissions are enough for the API. The user needs no access to minions besides, just as in Salt.
- `cache.fetch` opens everything in the cache, also grains and pillar of all minions, whatever `salt.restrict_minions` and `salt.restrict_pillar` say, because the user can get the same from Salt. Salt's `tokens` and `master_keys` banks stay closed.
- Superusers and staff can do everything.
- Deleting minions on the Minions page needs `cache.flush`, besides the wheel function `key.delete`.

For example, a service account that isn't a superuser can clean up minions with this:

```yaml
external_auth:
  agartha:
    my-service-account:
      - '@wheel':
          - key.delete
      - '@runner':
          - cache.flush
```

Such accounts can then also run these functions in Salt itself. Agartha reads permissions at sign-in, so accounts have to sign in again after a change. For [tokens for chosen actions](#tokens-for-service-accounts), it reads them again by itself.

**When you update:** before this setting existed, everyone who could read all minions and run anything, even just `test.ping`, could also delete from the cache and write to it. Grant the functions above to the accounts that need them, or set `salt.restrict_cache: false` (or `AGARTHA_SALT_RESTRICT_CACHE=false`) to keep the old rules.

#### Restricting pillar

By default everyone who can see a minion can read its pillar, even if Salt only lets them run `test.ping` there. Set `salt.restrict_pillar: true` (or `AGARTHA_SALT_RESTRICT_PILLAR=true`) to open pillar only to users who could also get it from Salt:

- Users see the pillar of a minion if they may run `pillar.items`, `pillar.data`, `pillar.item`, `pillar.get`, `pillar.fetch` or `pillar.raw` on it. Rules match as in Salt, so `pillar.*` and `.*` count too, with a target or for all minions. `pillar.ls`, `pillar.keys` and `pillar.obfuscate` don't count, because they show no values. Neither do rules that only allow certain arguments.
- The runners `cache.pillar` and `pillar.show_pillar` open the pillar of all minions, also through `@runner`, `@cache` or `@pillar`.
- Without that, the pages say that the pillar is hidden. Filters, sorting, exports and the list of pillar keys treat it as missing.
- Results of `pillar.*` functions, of those two runners and of the wheel function `pillar_roots.read` are hidden in the same way. Users still see that the job ran and whether it succeeded.
- Events and the raw Salt cache can contain any pillar, so reading them also needs the pillar of all minions, or `cache.fetch` for the cache.
- API tokens never get more than their owner. Those without **Include pillar** don't get the results of `pillar.*` either, even if their owner is a superuser.
- Superusers and staff still see everything.

The setting hides pillar by where it is stored, not by its content. These can still show pillar values to users who can see the minion:

- Results of other functions that print them, such as the changes of a state, `cmd.run` or `config.get`, and with them conformity and the problems of runs.
- The arguments of jobs, and grains, mine data and Ansible facts that were filled from pillar.
- Salt itself. Agartha passes commands on and Salt applies its own rules: users who may run states or shell commands on a minion can usually get its pillar that way, and targeting by pillar (`I@`) can confirm guessed values.

### Single sign-on

Add `cas` or `oidc` to `auth.methods` and fill in the section of the same name in the configuration. Register Agartha at the sign-in service with `https://<host>/cas` as the CAS service, or `https://<host>/auth/oidc/callback` as the OpenID Connect redirect address.

- Everyone whom the service lets in gets an Agartha account without permissions. Salt still decides what they can see and do, so the username must be the one that Salt looks up in LDAP.
- For OpenID Connect, `oidc.username_claim` must hold a name that users can't choose themselves. Set `oidc.username_domain` if the claim looks like `user@example.com`.
- A username that belongs to a local account with a password can't use single sign-on. Clear the account's password in `auth_user` to switch it over.
- `auth.single_logout` also ends the session at the sign-in service. With OpenID Connect, register `https://<host>/login` as the address to return to.

### Administration

Superusers find **Administration** in the menu. There they can make other users superusers or not, let them sign in or not, mark service accounts, limit them to [API tokens](#tokens-for-service-accounts) and [reset a second factor](#two-factor-sign-in), without editing the database. Nobody can change their own account, and the last active superuser stays one. Being a superuser changes what Agartha shows and allows; Salt still decides which commands someone may run.

The page also lists every setting Agartha runs with, and whether it came from an environment variable, the configuration file or the defaults. Secrets only show whether they are set. Superusers can change the settings with a pencil there: notifications, alerts, how often the conformity data is refreshed, limits of API tokens and sign-ins, who needs a second factor, and the mirrors for Ansible. What the configuration file or an environment variable sets wins and is locked on the page, so deployments managed with GitOps keep one source of truth.

If the database is too old for the running version, because nobody ran `agartha migrate` after an update, the page says so and names the tables and columns that are missing. The server logs the same when it starts. It starts anyway, but parts of it fail until the database is updated.

### Database connections

Agartha shares PostgreSQL with Salt, so each Agartha server limits how many connections it opens. When all are in use, requests and jobs wait for a free one.

| Setting in `db` | Environment variable | Default | Meaning |
| --- | --- | --- | --- |
| `max_open_connections` | `AGARTHA_DB_MAX_OPEN_CONNECTIONS` | `20` | Connections of one server at most. At least 2, or 0 for no limit. |
| `max_idle_connections` | `AGARTHA_DB_MAX_IDLE_CONNECTIONS` | `5` | How many stay open while nothing uses them. |
| `connection_max_lifetime` | `AGARTHA_DB_CONNECTION_MAX_LIFETIME` | `30m` | When a connection is replaced. 0 means never. |
| `connection_max_idle_time` | `AGARTHA_DB_CONNECTION_MAX_IDLE_TIME` | `5m` | When an unused connection is closed. 0 means never. |

The limit counts per server. To size it, take `max_connections` of PostgreSQL (100 by default), subtract `superuser_reserved_connections` (3), what the Salt masters need at their busiest and what other programs use, and divide the rest by the number of Agartha servers. Count the additional servers that run during a rolling update. Leave one more connection per server for `/ready`, which opens one for a moment while all others are in use, and three for `agartha migrate`. For example, two servers with a third during updates and 30 connections for Salt leave (100 - 3 - 30 - 3 - 3) / 3 = 20 for each.

With PgBouncer in between, the servers share its `default_pool_size` (20 by default) with everything else that uses the same database and user. With `pool_mode = session`, Agartha's limits together must stay below that. With `pool_mode = transaction`, they may be higher, and queries then wait in PgBouncer. But a sign-in to Salt holds one connection for a lock while it uses a second one, and up to a quarter of `max_open_connections` can hold such locks. All servers' quarters together must stay well below the pool size, or sign-ins can wait for each other.

`GET /ready` doesn't fail because all connections are in use, only if the database doesn't answer. The [metrics](#metrics) show how many connections are in use and how long requests waited for one. If that time grows steadily, raise the limit.

### Forwarding the audit log

`forward` in the configuration sends every audit entry and the result of every run to other systems as it happens: to the standard output for the cluster's log collector, to an HTTP address such as an input of Logstash, Fluent Bit or Vector, or to a syslog server. Each event is one JSON object, `{"type": "audit" or "run", "time": ..., "data": ...}`. Results leave out the output of jobs, which can hold secrets. An entry for a job that Salt finishes later comes again with its final status and the same `id`. Events wait in a queue of 1000, so a slow receiver never holds up Agartha; when the queue is full, new events are dropped and the server log says so. Agartha never sends dropped events again, but the audit log in the database has all of its entries, until you let Agartha delete old ones.

### Deleting old audit entries

Agartha keeps the audit log for good unless `cleanup.audit_days` in the configuration, or `AGARTHA_CLEANUP_AUDIT_DAYS`, says after how many days to delete entries: 30 to 3650. Deleted entries can't be restored.

- Superusers see the setting on the Administration page but can't change it there, because someone could hide what they did by shortening the time. Set it to the same value on all servers that share a database, because the shortest time wins.
- Agartha deletes the entries of whole days, in UTC, so usually once a day. Each cleanup adds an entry to the audit log with the number of deleted entries and the date before which they were made. It has the username Agartha, is found under **Audit log** in the list of kinds, and is forwarded like any other. A large backlog takes several rounds, each with an entry of its own.
- The cleanup can't take entries from the forwarding queue, which holds its own copies. But entries that were dropped from the queue or that a receiver didn't accept exist only in the database. If the other system is your archive, keep entries here long enough to notice gaps there.

### Metrics

`GET /metrics` has numbers for Prometheus and similar systems: minions by conformity and when that was collected, quiet minions, waiting keys, functions that fail far more often than usual, today's returns by function and result, unfinished runs by state, including queued ones, and the [database connections](#database-connections) of the server that answers. They cover all minions, so they need the token from `metrics.token` in the configuration. Without a token there, the metrics are off.

```yaml
scrape_configs:
  - job_name: agartha
    scheme: https
    authorization:
      credentials_file: /etc/prometheus/agartha-token
    static_configs:
      - targets: [agartha.example.com]
```

## Backup and restore

### What to back up

| What | Why |
| --- | --- |
| The PostgreSQL database | It holds everything that users created: accounts, teams, credentials, playbooks, device lists, saved jobs, schedules, runs, the audit log and the settings from the Administration page. |
| The configuration | `config.yaml` and the `AGARTHA_*` environment variables. Neither is in the database. |
| `credentials.key`, and `credentials.old_key` if it is set | They decrypt the stored credentials and the secrets of authenticator apps. |
| `http.secret` | It signs sessions, and the secrets of webhooks come from it. |

Keep the keys apart from the backups of the database, such as in a password manager. Whoever has both can read all stored credentials and make the codes of all authenticator apps. If `config.yaml` holds the keys, that goes for the file too. Write down which key belongs to which backup when you [change the main key](#changing-the-main-key).

The database needs protection without the keys too. Only the secrets of credentials and authenticator apps are encrypted. Channels and the mail password from the Administration page are stored as they are, and Salt's tables can hold pillar, the output of jobs and tokens.

```bash
pg_dump --format=custom --file=agartha.dump --host=<host> --username=<user> <database>
```

### What is lost without a key

- **`credentials.key`:** the secrets of all credentials that are stored in Agartha. Nothing brings them back. The credentials themselves stay, with their names and who may use them, so their owners can enter the secrets again after you set a new key. Custom credentials have to be deleted and created again. Credentials that refer to a secret store work again once the sign-in to the store has its secret back. Codes for [two-factor sign-in](#two-factor-sign-in) stop working too, so those users need a recovery code or a reset.
- **`http.secret`:** with another one, everyone has to sign in again, and all webhooks get new secrets, which have to be entered at the Git servers again. API tokens and passwords keep working.
- **`credentials.delivery_key`:** nothing. Set a new one in Agartha and on the Salt master.

### Salt's tables

Salt's returner and cache modules write to the same database: `jids`, `salt_returns`, `salt_events`, `salt_cache` and, if Salt keeps its keys there, `salt_keys`. The names can differ, see `db.tables` in the configuration. A dump of the whole database includes them.

- Stop the Salt master and salt-api while you restore, or they write to the database meanwhile.
- With `salt_keys`, a restore also takes the keys of minions back to the time of the backup. Minions accepted since then wait to be accepted again, and keys deleted since then are back.
- The Salt master's own files, such as its configuration and `/etc/salt/pki`, aren't in the database. Back them up with the master.
- Jobs, returns and events can be most of the database. If you can do without them, leave out their rows, but not the tables, because Agartha's views need those: add `--exclude-table-data='*.salt_events' --exclude-table-data='*.salt_returns' --exclude-table-data='*.jids'` to `pg_dump`. After a restore, the history of jobs is empty then, and minions show no highstate until their next one.

### Restore

1. Stop all Agartha servers, the Salt master and salt-api.
2. Create an empty database and restore the dump into it. The user needs the right to create the extension `pgcrypto`.

   ```bash
   pg_restore --no-owner --exit-on-error --host=<host> --username=<user> --dbname=<database> agartha.dump
   ```

   With `--no-owner`, everything belongs to the user who restores, so use the one in `db.user`. If the Salt master has a database user of its own, check that it still has its rights.
3. Put the configuration back, with the `credentials.key` from the time of the backup. If you changed the key since then, set `credentials.key` to the new key and `credentials.old_key` to the one from then.
4. Run `agartha migrate`, with the version of Agartha that made the backup or a later one. It brings the tables of an older version up to date.
5. Run `agartha reencrypt`. It checks that every stored credential can be decrypted, and encrypts those with the old key again. Without `credentials.old_key` it changes nothing.
6. Start the Salt master, salt-api and Agartha.

### What to check afterwards

- `agartha reencrypt` listed no credentials that can't be decrypted, and `GET /ready` answers with 200.
- A playbook with a stored credential runs. That also shows that `agartha.delivery_key` on the Salt master fits.
- The Minions and Keys pages show what you expect. If Salt keeps its keys in the database, accept or delete the keys that changed since the backup.
- Accounts and API tokens are as they were at the time of the backup. Deactivate, delete or revoke again what was removed since then, and change passwords again that were changed for a reason.
- Schedules go on by themselves. Those whose time passed more than 10 minutes ago are listed as missed and run at their next time. Runs that were queued less than 24 hours ago still start, so cancel those that you don't want on the Saved jobs page.
- A push to a repository with a webhook starts its schedule.

## Releases

Git tags are the source of truth for Agartha release versions. Pull requests
run the quality gate and build the debug image variants with symbols retained.
Pull requests from branches in this repository also publish development images
with immutable version/date/commit tags and movable `pr-<number>` tags. Forked
pull requests build the same images without receiving registry credentials or
publishing them.

[Release Please](https://github.com/googleapis/release-please) maintains a
release pull request from conventional commit messages. A `fix:` commit proposes
a patch release, and `feat:` proposes a minor release. A commit marked as a
breaking change also proposes a minor release while the version is 0.x
(`bump-minor-pre-major` in `release-please-config.json`), and a major release
after that. To release 1.0.0, add the footer `Release-As: 1.0.0` to a commit.
Release Please only picks the version. The changelog, upgrade notes included,
comes from the fragments in [changelog/](changelog/README.md): each time Release
Please updates the release pull request, the release workflow gathers them into
`CHANGELOG.md` there, and after the release it puts the same section in the
GitHub Release. Merging the release pull request
creates the semantic version tag and GitHub Release, then publishes the images
with that version.

The `.release-please-manifest.json` file tracks the most recent release version
and is maintained by Release Please. Development builds use that base version
and identify the exact source as
`<version>-<commit timestamp>-<commit>`. Release builds receive their clean
semantic version from the GitHub release tag.

### Checks on the release pull request

GitHub doesn't start checks by itself for pull requests that a workflow opens
with its own token. To see them before you merge a release pull request, choose
**Approve workflows to run** on it. The release runs the quality gate again
before it publishes the images. The nightly release doesn't need this approval.

### Verifying images

Releases after 0.66.0 are signed with [cosign](https://github.com/sigstore/cosign)
through GitHub's OIDC, so there is no key to keep or to trust. The signature
proves that `image-sign.yml` on `master` of this repository signed the image. It
needs cosign 3:

```bash
cosign verify docker.io/pcm0/agartha:latest \
  --certificate-identity https://github.com/PaulChristophel/agartha/.github/workflows/image-sign.yml@refs/heads/master \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
```

The output has the digest that was checked. Deploy
`docker.io/pcm0/agartha@sha256:...` to be sure to run exactly that image.

Each image has two signed SBOMs in SPDX format: one for the Go modules and the
packages of the distribution, and one for the frontend packages. To save them,
one JSON document per line:

```bash
cosign verify-attestation docker.io/pcm0/agartha:latest --type spdxjson \
  --certificate-identity https://github.com/PaulChristophel/agartha/.github/workflows/image-sign.yml@refs/heads/master \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  | jq -c '.payload | @base64d | fromjson | .predicate' > agartha-sboms.jsonl
```

Development images (`pr-<number>` and the like) are not signed.

## Contributing

We welcome contributions to Agartha! If you'd like to contribute, please follow these steps:

1. Fork the repository.
2. Create a new branch: `git checkout -b feature/your-feature-name`.
3. Make your changes.
4. Commit your changes.
5. Push the branch.
6. Open a pull request.

## License

Agartha is licensed under the AGPL-3.0 License. See the [LICENSE](./LICENSE) file for more information.
