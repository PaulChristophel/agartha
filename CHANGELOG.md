# Changelog

All notable changes to Agartha are listed here, newest first. Each change is described in a fragment
in [changelog/](changelog/README.md) and gathered here when it is released, in the manner of Salt's
changelog. Releases before 0.25.0 are not listed; see the Git history for those.

## 0.72.1 (2027-01-02)

### Fixed

- The States page no longer says that a file isn't text or doesn't exist when Salt refused to read it because it is
  a symbolic link out of its folder in `file_roots`. It now names that as a possible reason. [#299](https://github.com/PaulChristophel/agartha/pull/299)

## 0.72.0 (2027-01-02)

### Upgrade Notes

- If the Salt master already has `extras/pillar/agartha.py` with `written_pillar: true` or `extras/tops/agartha.py`,
  replace them with the current ones and restart the master after you updated Agartha. The old ones ignore
  inventories, pillar environments and targets other than IDs and patterns. [#298](https://github.com/PaulChristophel/agartha/pull/298)

### Fixed

- The dashboard shows the version of Ansible 2.10 and earlier on the Salt master, instead of saying that
  Ansible isn't installed. [#291](https://github.com/PaulChristophel/agartha/pull/291)
- Jobs of salt-ssh no longer show as failed where they worked, also those from before the update.
  **Run again** and **Save job** use salt-ssh again instead of looking for minions with these names, and
  states that salt-ssh applied are shown like those of minions. Hosts where a state can't be rendered
  now count as failed in runs with salt-ssh.

### Added

- A runner can have several versions of Ansible, and each playbook run, saved job or command on devices
  can choose one as its **Ansible environment**. Install them on the page of a device list, for example
  ansible-core 2.16 for hosts with an old Python such as RHEL 8. ansible-core 2.16 is now the oldest
  version that Agartha is tested with, and **Check runner** warns about older ones. [#291](https://github.com/PaulChristophel/agartha/pull/291)
- Playbook runs can deal with minions that don't answer: restart their Salt minion with salt-ssh first, or, for
  playbooks from the Salt master, reach them over SSH instead. Both are off by default and need SSH access from the
  Salt master; see "Options of playbook runs" in the README. [#293](https://github.com/PaulChristophel/agartha/pull/293)
- The new pages **States** and **Pillar** show the files in the `file_roots` and `pillar_roots` of the Salt
  master, if Salt lets the user read them. Users can also write states there, with the files that those
  use, and pillar for chosen minions. Salt gets them once the master has the module
  `extras/fileserver/agartha.py` and the current `extras/pillar/agartha.py`; see **States and pillar** in
  the README, also for how to keep Salt from storing the pillar files that people look at. [#295](https://github.com/PaulChristophel/agartha/pull/295)
- States written in Agartha can be part of the highstate of chosen minions, without a change to `top.sls`,
  if Salt lets the user run `state.apply` on them. This needs the new module `extras/tops/agartha.py` on
  the master. They can also be in any Salt environment, such as `dev` and `prod`, which
  `salt.state_environments` can limit. [#296](https://github.com/PaulChristophel/agartha/pull/296)
- The result of a playbook run, the history and rollouts name the minions that didn't answer until they were restarted,
  or that Ansible reaches over SSH instead, and say why a restart failed. The API returns them as `recovered`. As with
  every update, `agartha migrate` adds the column that this needs. [#297](https://github.com/PaulChristophel/agartha/pull/297)
- States and pillar written in Agartha can choose their minions with any of Salt's matchers, such as grains, pillar,
  subnets, nodegroups and compound targets, and with inventories.

  Pillar written in Agartha can be in any Salt environment, such as `dev` and `prod`. Minions with a `pillarenv` only
  get the pillar of that one. [#298](https://github.com/PaulChristophel/agartha/pull/298)
- Jobs of salt-ssh are marked on the Jobs page, can be filtered with **Ran through**, and show who
  started them in Agartha. Runs, schedules and the Run page link to them, and can retry them on the
  hosts where they failed. Lists that are offered to salt-ssh have a **Run with salt-ssh** button.

## 0.71.0 (2027-01-01)

### Upgrade Notes

- Run `agartha migrate` with this version before you start it. It adds the columns for reporting results
  to Git. [#289](https://github.com/PaulChristophel/agartha/pull/289)

### Fixed

- When salt-api stops or returns a server error while it starts a job, Agartha looks for the job in
  Salt's records for up to two minutes and follows it, instead of marking the run as failed although the
  job runs. This doesn't work for jobs on the Salt master, whose message now says that they may have run. [#283](https://github.com/PaulChristophel/agartha/pull/283)
- `agartha migrate` no longer hangs behind a connection pooler such as PgBouncer in transaction mode.
  Its lock used to stay behind on a pooled server connection when a migration was interrupted, and kept
  every later migration of the database waiting without a word, for as long as the pooler kept that
  connection. A migration that waits now logs which session holds the lock, once a minute. [#290](https://github.com/PaulChristophel/agartha/pull/290)

### Added

- When Agartha doesn't know whether Salt got a job, the run says that Agartha looks for the job in Salt's
  records, instead of only showing "Starting" for minutes. [#287](https://github.com/PaulChristophel/agartha/pull/287)
- A schedule that a push or tag in Git starts can mark the commit as pending, passed or failed on GitHub,
  GitLab, Gitea or Forgejo, with a link to the run. Turn on **Report the result to Git** in the schedule,
  and choose a Git access token that may write commit statuses. The Git server must be listed in
  `playbooks.import_hosts`. [#289](https://github.com/PaulChristophel/agartha/pull/289)

## 0.70.0 (2027-01-01)

### Upgrade Notes

- Run `agartha migrate` with this version before you start it. It adds the tables and columns for
  change freezes. [#279](https://github.com/PaulChristophel/agartha/pull/279)

### Changed

- The changelog is written for people deciding whether to upgrade, grouped as Removed, Deprecated,
  Changed, Fixed, Added and Security, with each entry linked to its pull request. [#281](https://github.com/PaulChristophel/agartha/pull/281)

### Fixed

- A rollout's page no longer stays blank when one of its steps runs a saved job that was created
  through the API without keyword arguments. [#273](https://github.com/PaulChristophel/agartha/pull/273)
- When a page crashes, it shows the error and a reload button instead of leaving all of Agartha blank.
  After an update, a tab opened on the old version says that Agartha may have been updated. [#276](https://github.com/PaulChristophel/agartha/pull/276)
- When Agartha dies while it gives a job to Salt, it finds the job again after a restart and follows it,
  instead of marking the run as failed although the job ran. This doesn't work for jobs on the Salt
  master, batches and salt-ssh, whose message now says that they may have run. [#282](https://github.com/PaulChristophel/agartha/pull/282)

### Added

- Superusers can plan change freezes, once or on a repeating schedule, for example to allow changes
  only in a nightly maintenance window. During a freeze, runs started by schedules, webhooks and API
  tokens wait in the queue or don't start, as the freeze says, and rollouts pause before their next
  step. Runs started by hand still go ahead, and superusers can exempt saved jobs. [#274](https://github.com/PaulChristophel/agartha/pull/274)
- When the database is older than the running version, because nobody ran `agartha migrate` after an
  update, the log says so at startup and the administration page shows a warning on every tab. [#279](https://github.com/PaulChristophel/agartha/pull/279)
- The overview links the running version to a new Changelog page, and says when a newer release of
  Agartha is out, with what changed since. Agartha asks GitHub once a day; set `updates.check: false`
  where it can't or mustn't reach GitHub. [#281](https://github.com/PaulChristophel/agartha/pull/281)

## 0.69.0 (2027-01-01)

### Added

- Superusers can create job tokens for service accounts. [#271](https://github.com/PaulChristophel/agartha/pull/271)

## 0.68.0 (2026-12-31)

### Fixed

- Watching a run keeps going after a failed read, without reading its output again. [#267](https://github.com/PaulChristophel/agartha/pull/267)

### Added

- API tokens for service accounts, limited to chosen actions. [#268](https://github.com/PaulChristophel/agartha/pull/268)

## 0.67.0 (2026-12-31)

### Fixed

- `salt.insecure` now applies to all connections to salt-api. [#261](https://github.com/PaulChristophel/agartha/pull/261)
- Stop reading from the database when the client has gone away. [#263](https://github.com/PaulChristophel/agartha/pull/263)

### Added

- Two-factor sign-in for local and LDAP accounts. [#265](https://github.com/PaulChristophel/agartha/pull/265)
- Change `credentials.key` without losing stored credentials or second factors. [#264](https://github.com/PaulChristophel/agartha/pull/264) [#265](https://github.com/PaulChristophel/agartha/pull/265)
- Delete old audit entries after `cleanup.audit_days`. [#262](https://github.com/PaulChristophel/agartha/pull/262)
- Limit the database connections of each server. [#263](https://github.com/PaulChristophel/agartha/pull/263)
- Released images are signed and come with SBOMs. [#260](https://github.com/PaulChristophel/agartha/pull/260)

### Security

- Passwords, tokens and command arguments are kept out of the server log. [#261](https://github.com/PaulChristophel/agartha/pull/261)

## 0.66.0 (2026-12-31)

### Changed

- Updated dependencies.

### Added

- A setting that ignores harmless functions when deciding what users can read. [#257](https://github.com/PaulChristophel/agartha/pull/257)
- A setting that restricts who can read pillar. [#255](https://github.com/PaulChristophel/agartha/pull/255)
- Rollout steps can require the approval of someone else. [#254](https://github.com/PaulChristophel/agartha/pull/254)
- Limit how many runs of a job, and how many playbooks on a runner, go on at once. [#256](https://github.com/PaulChristophel/agartha/pull/256)
- The API of Salt's cache follows Salt's cache permissions. [#259](https://github.com/PaulChristophel/agartha/pull/259)
- Notify about runs started by hand or with an API token. [#256](https://github.com/PaulChristophel/agartha/pull/256)

## 0.65.1 (2026-12-31)

### Fixed

- The Salt modules support psycopg 3 and pg_pool, including when reading teams. [#250](https://github.com/PaulChristophel/agartha/pull/250) [#251](https://github.com/PaulChristophel/agartha/pull/251)

## 0.65.0 (2026-12-31)

### Added

- Add teams from Salt groups and show Salt permissions. [#247](https://github.com/PaulChristophel/agartha/pull/247)
- Let teams have permissions in Salt. [#249](https://github.com/PaulChristophel/agartha/pull/249)

### Security

- Stop returning the sign-in token hash with user settings. [#246](https://github.com/PaulChristophel/agartha/pull/246)

## 0.64.10 (2026-12-30)

### Changed

- Updated dependencies.

## 0.64.9 (2026-12-29)

### Changed

- Updated dependencies.

## 0.64.8 (2026-12-28)

### Changed

- Updated dependencies.

## 0.64.7 (2026-12-27)

### Changed

- Updated dependencies.

## 0.64.6 (2026-12-26)

### Changed

- Updated dependencies.

## 0.64.5 (2026-12-25)

### Changed

- Updated dependencies.

## 0.64.4 (2026-12-24)

### Changed

- Updated dependencies.

## 0.64.3 (2026-12-24)

### Fixed

- Use the Python of Salt where the one of the system is too old for Ansible. [#237](https://github.com/PaulChristophel/agartha/pull/237)

## 0.64.2 (2026-12-24)

### Fixed

- Don't show jobs with several functions as failed. [#236](https://github.com/PaulChristophel/agartha/pull/236)
- Show which minions a job retry covers, and ask first. [#234](https://github.com/PaulChristophel/agartha/pull/234)

## 0.64.1 (2026-12-24)

### Fixed

- Keep trying when a database timeout stops the migration. [#232](https://github.com/PaulChristophel/agartha/pull/232)

## 0.64.0 (2026-12-23)

### Added

- List all minions where a state fails. [#228](https://github.com/PaulChristophel/agartha/pull/228)
- Run a single failed state again. [#229](https://github.com/PaulChristophel/agartha/pull/229)

### Security

- Keep pillar from API tokens unless allowed. [#230](https://github.com/PaulChristophel/agartha/pull/230)

## 0.63.0 (2026-12-23)

### Fixed

- Keep long lists of minions out of the address of the Run page. [#214](https://github.com/PaulChristophel/agartha/pull/214)
- Show runs of salt.cmd with a failed command as failed. [#213](https://github.com/PaulChristophel/agartha/pull/213)

### Added

- Alert when functions fail far more often than usual. [#217](https://github.com/PaulChristophel/agartha/pull/217)
- API tokens that only read, or only run chosen jobs. [#218](https://github.com/PaulChristophel/agartha/pull/218)
- Delete many minions at once. [#216](https://github.com/PaulChristophel/agartha/pull/216)
- Follow events and runs live. [#225](https://github.com/PaulChristophel/agartha/pull/225)
- List open problems. [#222](https://github.com/PaulChristophel/agartha/pull/222)
- Metrics for Prometheus. [#224](https://github.com/PaulChristophel/agartha/pull/224)
- Open the returns behind the Functions chart. [#215](https://github.com/PaulChristophel/agartha/pull/215)
- Read a single saved job, schedule or team. [#221](https://github.com/PaulChristophel/agartha/pull/221)
- Repeat a request for a run without starting it twice. [#220](https://github.com/PaulChristophel/agartha/pull/220)
- Show the most common failing states. [#223](https://github.com/PaulChristophel/agartha/pull/223)
- Wait for the end of a run in one request. [#219](https://github.com/PaulChristophel/agartha/pull/219)
- Watch events as they arrive. [#226](https://github.com/PaulChristophel/agartha/pull/226)

## 0.62.0 (2026-12-23)

### Fixed

- Complete all minions on the command line and keep small pages small. [#191](https://github.com/PaulChristophel/agartha/pull/191)
- Filter returns by functions that ran in one command. [#184](https://github.com/PaulChristophel/agartha/pull/184)
- Run commands with several functions again. [#190](https://github.com/PaulChristophel/agartha/pull/190)
- Search all functions when suggesting them. [#189](https://github.com/PaulChristophel/agartha/pull/189)
- Show only one minion's returns when its page links to them. [#188](https://github.com/PaulChristophel/agartha/pull/188)
- Show the real result of runners and wheel functions. [#212](https://github.com/PaulChristophel/agartha/pull/212)

### Added

- Add a search box to every page. [#197](https://github.com/PaulChristophel/agartha/pull/197)
- Add quick time ranges to the lists. [#196](https://github.com/PaulChristophel/agartha/pull/196)
- Alert about problems with minions. [#206](https://github.com/PaulChristophel/agartha/pull/206)
- Ask before running on many minions. [#204](https://github.com/PaulChristophel/agartha/pull/204)
- Calculate key fingerprints from the database. [#193](https://github.com/PaulChristophel/agartha/pull/193)
- Compare two minions. [#208](https://github.com/PaulChristophel/agartha/pull/208)
- Delete old jobs and events if asked to. [#210](https://github.com/PaulChristophel/agartha/pull/210)
- Export jobs and returns to CSV. [#201](https://github.com/PaulChristophel/agartha/pull/201)
- Filter jobs, returns and events by function and arguments. [#187](https://github.com/PaulChristophel/agartha/pull/187)
- Group the menu. [#202](https://github.com/PaulChristophel/agartha/pull/202)
- Link the dashboard counts to the pages behind them. [#192](https://github.com/PaulChristophel/agartha/pull/192)
- Make the minion details page easier to use. [#186](https://github.com/PaulChristophel/agartha/pull/186)
- Offer recent commands on the Run page. [#199](https://github.com/PaulChristophel/agartha/pull/199)
- Refresh the lists by hand or every 10 seconds. [#198](https://github.com/PaulChristophel/agartha/pull/198)
- Save filters and share them with teams. [#207](https://github.com/PaulChristophel/agartha/pull/207)
- Search, copy, download and shorten outputs. [#200](https://github.com/PaulChristophel/agartha/pull/200)
- Select all minions that match the filters. [#209](https://github.com/PaulChristophel/agartha/pull/209)
- Show arguments in the job and return lists. [#194](https://github.com/PaulChristophel/agartha/pull/194)
- Show conformity over time. [#205](https://github.com/PaulChristophel/agartha/pull/205)
- Show how often functions run and fail over time. [#211](https://github.com/PaulChristophel/agartha/pull/211)
- Show the fingerprints of keys and link to their minions. [#193](https://github.com/PaulChristophel/agartha/pull/193)
- Show the results of jobs in the job list. [#195](https://github.com/PaulChristophel/agartha/pull/195)
- Test states first on the Run page. [#203](https://github.com/PaulChristophel/agartha/pull/203)

## 0.61.1 (2026-12-23)

### Changed

- Updated dependencies.

## 0.61.0 (2026-12-23)

### Added

- Check what a runner has and lacks. [#179](https://github.com/PaulChristophel/agartha/pull/179)
- Install Ansible content and packages from own mirrors. [#178](https://github.com/PaulChristophel/agartha/pull/178)

## 0.60.0 (2026-12-23)

### Fixed

- Confirm risky minion actions and show failures. [#168](https://github.com/PaulChristophel/agartha/pull/168)
- Give pages matching titles and lists a complete order. [#174](https://github.com/PaulChristophel/agartha/pull/174)
- Load the output of a job's minions only when it is opened. [#175](https://github.com/PaulChristophel/agartha/pull/175)
- Make the conformity, return and event detail pages clearer. [#173](https://github.com/PaulChristophel/agartha/pull/173)
- Make the job, return and event lists reliable to filter. [#169](https://github.com/PaulChristophel/agartha/pull/169)
- Make the minion list reliable to filter and export. [#170](https://github.com/PaulChristophel/agartha/pull/170)
- Return to the page that asked to sign in. [#176](https://github.com/PaulChristophel/agartha/pull/176)
- Show minions with broken or no highstates in conformity. [#166](https://github.com/PaulChristophel/agartha/pull/166)
- Show the right minion details and stop hiding failures. [#172](https://github.com/PaulChristophel/agartha/pull/172)

### Added

- Make the conformity page easier to use. [#165](https://github.com/PaulChristophel/agartha/pull/165)
- Show older runs and search schedules, teams and credentials. [#177](https://github.com/PaulChristophel/agartha/pull/177)
- Summarize conformity and show how old its data is. [#167](https://github.com/PaulChristophel/agartha/pull/167)

## 0.59.1 (2026-12-22)

### Fixed

- Keep Ansible facts from playbooks run from the Salt master. [#162](https://github.com/PaulChristophel/agartha/pull/162)

## 0.59.0 (2026-12-22)

### Added

- Show the Ansible facts tab after grains and pillar, only with facts. [#160](https://github.com/PaulChristophel/agartha/pull/160)

## 0.58.0 (2026-12-22)

### Added

- Add dashboard cards for approvals, failures, schedules and quiet minions. [#157](https://github.com/PaulChristophel/agartha/pull/157)
- Add dashboard cards for devices in trouble and sync problems. [#157](https://github.com/PaulChristophel/agartha/pull/157)
- Add dashboard cards for recent activity and expiring tokens. [#157](https://github.com/PaulChristophel/agartha/pull/157)
- Dashboard cards and an arrangeable dashboard. [#157](https://github.com/PaulChristophel/agartha/pull/157)
- Let superusers change some settings on the administration page. [#159](https://github.com/PaulChristophel/agartha/pull/159)
- Let users arrange the dashboard. [#157](https://github.com/PaulChristophel/agartha/pull/157)
- Show Ansible facts on the minion detail page. [#156](https://github.com/PaulChristophel/agartha/pull/156)

## 0.57.0 (2026-12-22)

### Added

- Read the versions that the Salt master records at startup. [#154](https://github.com/PaulChristophel/agartha/pull/154)

## 0.56.0 (2026-12-22)

### Added

- Show the Ansible version and keep the versions for an hour. [#152](https://github.com/PaulChristophel/agartha/pull/152)

## 0.55.1 (2026-12-22)

### Fixed

- Stop the dashboard from showing "Missing auth token". [#150](https://github.com/PaulChristophel/agartha/pull/150)

## 0.55.0 (2026-12-22)

### Added

- Edit rollouts as a graph. [#148](https://github.com/PaulChristophel/agartha/pull/148)

## 0.54.0 (2026-12-22)

### Fixed

- Keep double braces out of the API documentation. [#146](https://github.com/PaulChristophel/agartha/pull/146)
- Satisfy the linters. [#146](https://github.com/PaulChristophel/agartha/pull/146)

### Added

- Add an administration page for superusers. [#146](https://github.com/PaulChristophel/agartha/pull/146)
- Add custom credential types. [#146](https://github.com/PaulChristophel/agartha/pull/146)
- Add smart device lists. [#146](https://github.com/PaulChristophel/agartha/pull/146)
- Administration, smart lists, ad hoc commands, custom credential types and more. [#146](https://github.com/PaulChristophel/agartha/pull/146)
- Forward the audit log and run results. [#146](https://github.com/PaulChristophel/agartha/pull/146)
- Keep host recaps and device facts from playbooks. [#146](https://github.com/PaulChristophel/agartha/pull/146)
- Let approvals in rollouts time out. [#146](https://github.com/PaulChristophel/agartha/pull/146)
- Read secrets from AWS Secrets Manager and Azure Key Vault. [#146](https://github.com/PaulChristophel/agartha/pull/146)
- Run ad hoc commands on device lists. [#146](https://github.com/PaulChristophel/agartha/pull/146)
- Run playbooks from the master by default where allowed. [#146](https://github.com/PaulChristophel/agartha/pull/146)

## 0.53.0 (2026-12-22)

### Added

- Compare runners with salt-ssh on the help page. [#144](https://github.com/PaulChristophel/agartha/pull/144)
- Offer device lists to salt-ssh. [#144](https://github.com/PaulChristophel/agartha/pull/144)
- Offer device lists to salt-ssh, and more help. [#144](https://github.com/PaulChristophel/agartha/pull/144)
- Show examples of webhook jobs on the help page. [#144](https://github.com/PaulChristophel/agartha/pull/144)

## 0.52.0 (2026-12-21)

### Added

- Explain scheduling on the help page. [#142](https://github.com/PaulChristophel/agartha/pull/142)

## 0.51.0 (2026-12-21)

### Added

- Explain Agartha on a help page. [#140](https://github.com/PaulChristophel/agartha/pull/140)

## 0.50.0 (2026-12-21)

### Fixed

- Stop changing the api_tokens table at every start. [#137](https://github.com/PaulChristophel/agartha/pull/137)

### Security

- Slow down guessing passwords at sign-in. [#137](https://github.com/PaulChristophel/agartha/pull/137)

## 0.49.1 (2026-12-21)

### Fixed

- Accept 7 for Sunday in schedules and drop outdated syncs. [#135](https://github.com/PaulChristophel/agartha/pull/135)
- Copy and fetch files correctly in playbooks from the Salt master. [#135](https://github.com/PaulChristophel/agartha/pull/135)
- Keep the pages working when a minion has no highstate. [#135](https://github.com/PaulChristophel/agartha/pull/135)
- Repair file copies in playbooks, stuck pages and unclear errors. [#135](https://github.com/PaulChristophel/agartha/pull/135)

## 0.49.0 (2026-12-21)

### Added

- Branch rollouts and pass values between their steps. [#133](https://github.com/PaulChristophel/agartha/pull/133)

## 0.48.0 (2026-12-21)

### Added

- Fill device lists with inventory plugins of Ansible. [#131](https://github.com/PaulChristophel/agartha/pull/131)

## 0.47.0 (2026-12-21)

### Added

- Read credentials from HashiCorp Vault and 1Password. [#129](https://github.com/PaulChristophel/agartha/pull/129)

## 0.46.0 (2026-12-21)

### Fixed

- Let migrations wait longer for tables that are in use. [#127](https://github.com/PaulChristophel/agartha/pull/127)

### Added

- Read Git repositories over SSH and keep device lists in Git. [#127](https://github.com/PaulChristophel/agartha/pull/127)

## 0.45.0 (2026-12-21)

### Added

- Follow Git repositories and keep Ansible groups in inventories. [#125](https://github.com/PaulChristophel/agartha/pull/125)

## 0.44.0 (2026-12-21)

### Added

- Use several SSH keys from a runner and handle key paths at import. [#123](https://github.com/PaulChristophel/agartha/pull/123)

## 0.43.1 (2026-12-21)

### Fixed

- Keep migrations from failing when another session replaces alter_time. [#121](https://github.com/PaulChristophel/agartha/pull/121)

## 0.43.0 (2026-12-21)

### Added

- Run playbooks on devices without a minion from a runner. [#119](https://github.com/PaulChristophel/agartha/pull/119)

## 0.42.0 (2026-12-21)

### Added

- Share run history with teams, export and import, more playbook options. [#117](https://github.com/PaulChristophel/agartha/pull/117)

## 0.41.0 (2026-12-21)

### Added

- Add saved inventories. [#115](https://github.com/PaulChristophel/agartha/pull/115)
- Add saved inventories, teams and roles. [#115](https://github.com/PaulChristophel/agartha/pull/115)
- Add teams and roles. [#115](https://github.com/PaulChristophel/agartha/pull/115)

## 0.40.0 (2026-12-21)

### Fixed

- Keep database poolers from breaking queries after an update. [#113](https://github.com/PaulChristophel/agartha/pull/113)

### Added

- Add approval steps and Git webhooks. [#113](https://github.com/PaulChristophel/agartha/pull/113)

## 0.39.0 (2026-12-21)

### Added

- Add staged rollouts. [#111](https://github.com/PaulChristophel/agartha/pull/111)

## 0.38.0 (2026-12-21)

### Added

- Encrypt credentials on their way to the Salt master. [#109](https://github.com/PaulChristophel/agartha/pull/109)

## 0.37.1 (2026-12-21)

### Fixed

- Keep credentials out of the pillar cache of Salt 3008. [#107](https://github.com/PaulChristophel/agartha/pull/107)

## 0.37.0 (2026-12-21)

### Fixed

- Parse secret variables without an undeclared package. [#105](https://github.com/PaulChristophel/agartha/pull/105)
- Render the API docs again. [#105](https://github.com/PaulChristophel/agartha/pull/105)

### Added

- Add a credential store for playbooks. [#105](https://github.com/PaulChristophel/agartha/pull/105)

## 0.36.0 (2026-12-20)

### Added

- Make the lifetime of API tokens configurable. [#103](https://github.com/PaulChristophel/agartha/pull/103)

## 0.35.0 (2026-12-20)

### Added

- Add job surveys, one-click retry of failed minions and API tokens. [#101](https://github.com/PaulChristophel/agartha/pull/101)

## 0.34.1 (2026-12-20)

### Security

- Send Salt a hash of the whole session token. [#99](https://github.com/PaulChristophel/agartha/pull/99)

## 0.34.0 (2026-12-20)

### Added

- Schedule saved jobs, save playbook runs and send notifications. [#97](https://github.com/PaulChristophel/agartha/pull/97)

## 0.33.0 (2026-12-20)

### Added

- Show the progress of playbooks on the Salt master and stop jobs. [#94](https://github.com/PaulChristophel/agartha/pull/94)

### Security

- Hide Salt credentials in stored jobs. [#95](https://github.com/PaulChristophel/agartha/pull/95)
- Offer playbook runs from the master only with full Salt access. [#93](https://github.com/PaulChristophel/agartha/pull/93)

## 0.32.0 (2026-12-20)

### Added

- Let Salt decide who can run playbooks from the master. [#91](https://github.com/PaulChristophel/agartha/pull/91)

## 0.31.0 (2026-12-20)

### Added

- Run playbooks from the Salt master. [#89](https://github.com/PaulChristophel/agartha/pull/89)

## 0.30.0 (2026-12-20)

### Added

- Add Ansible to the minion's path with a systemd drop-in. [#87](https://github.com/PaulChristophel/agartha/pull/87)

## 0.29.1 (2026-12-20)

### Fixed

- Keep playbook steps from timing out when minions are down. [#85](https://github.com/PaulChristophel/agartha/pull/85)

## 0.29.0 (2026-12-20)

### Fixed

- Create the audit log table in databases with JSONB storage. [#82](https://github.com/PaulChristophel/agartha/pull/82)

### Added

- Limit what users can read to the minions Salt lets them manage. [#83](https://github.com/PaulChristophel/agartha/pull/83)

## 0.28.0 (2026-12-20)

### Fixed

- Keep users signed in when Salt refuses a command. [#80](https://github.com/PaulChristophel/agartha/pull/80)

### Added

- Add single sign-on with CAS and OpenID Connect. [#80](https://github.com/PaulChristophel/agartha/pull/80)

## 0.27.0 (2026-12-20)

### Added

- Add a preferences page with dark mode and defaults. [#78](https://github.com/PaulChristophel/agartha/pull/78)

## 0.26.0 (2026-12-20)

### Added

- Record sign-ins and user actions in an audit log. [#76](https://github.com/PaulChristophel/agartha/pull/76)

## 0.25.0 (2026-12-19)

### Added

- Edit, add and delete files in Ansible projects. [#74](https://github.com/PaulChristophel/agartha/pull/74)
