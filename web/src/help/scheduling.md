# Scheduling

You can schedule Salt commands, `salt-run` commands, Ansible playbooks and rollouts. It takes two steps: save what should run as a job, then give the job a schedule.

## Schedule an Ansible playbook

1. Open the [playbook](/playbooks) and save your changes.
2. Under **Run Ansible**, choose where it runs, the target and the options, just as if you ran it now.
3. Press **Save as job…** and give it a name. Choose the playbook version too:
   - **The latest version at the time of the run** follows your changes, and those from Git.
   - **Always version …** keeps running the same one until you change the job.
4. On [Saved jobs](/saved-jobs), press **Run** once to check that it works.
5. Press **Schedule…** next to it, and choose when it runs.

This works for playbooks on each minion, from a runner and from the Salt master. Leave out **Check only** when you save the job, unless you only want a report of what would change.

## Schedule a Salt command

1. On [Saved jobs](/saved-jobs), choose **New job**.
2. Write the command as on Salt's command line, for example `salt 'web*' state.apply`.
3. Save it, then press **Schedule…** next to it.

You can also set it up on the [Run](/run) page and press **Save job** there.

## Schedule a salt-run command

The same as above, with `salt-run` in the command:

| Command | What it does |
| --- | --- |
| `salt-run manage.down` | Lists the minions that don't answer |
| `salt-run state.orchestrate orch.deploy` | Runs an orchestration |

You need Salt's permission for that runner function, for example `@runner`.

## Choose when it runs

Under **Repeat**, choose once, every hour, every day, days of the week, every month, or a cron expression. **After a push or tag in Git** starts the job when something changes in a repository instead, [as below](#run-a-job-after-a-push-to-git).

- **Time zone** decides what 02:00 means. Check it before you save.
- **Time limit** decides when missing results count as a failure. It doesn't stop the job.
- **Notify** sends a message after a failure or after every run, if notifications are set up. It counts for the runs of this schedule. The saved job has [a setting of its own](#get-a-message-about-other-runs) for the others.
- If the job asks for values, the schedule keeps the answers.

[Schedules](/schedules) shows when each job runs next and how the last runs went. You can pause a schedule there.

## Get a message about other runs

Edit the job on [Saved jobs](/saved-jobs) and choose **Notify**. This is for runs that someone starts with **Run** or with an API token, and nobody gets a message unless you choose it. Runs by a schedule follow the schedule instead, so you never get two messages about one run.

**Email address of whoever runs it** sends the message to the person who started that run. A rollout also sends a message when a step waits for an approval. Its steps don't send any of their own.

## Keep runs from overlapping

Edit the job and choose what happens **If another run hasn’t finished**:

- **Start it anyway** is the default.
- **Wait for it** queues the new run. It starts once the others are done, in the order in which they came. After 24 hours in the queue it fails.
- **Don’t start** refuses the new run. A schedule lists it as missed.

[Saved jobs](/saved-jobs) lists what is queued, with a button to cancel it. A queued run starts with the permissions that you have by then, and its time limit counts from there. Steps of a rollout always wait.

A schedule also never starts a job again while its own previous run goes on or waits.

## Change freezes

A change freeze is a time in which Agartha starts nothing on its own, such as the end of the year or every working day from 06:00 to 22:00. Superusers plan freezes under **Administration → Change freezes**. While one is on, [Saved jobs](/saved-jobs), [Schedules](/schedules), [Run](/run) and the page of each playbook say so.

- Runs by schedules, webhooks and API tokens **wait for the end** or **don't start**, as the freeze says. Runs that wait are queued, and start as soon as the freeze ends. You can cancel them on [Saved jobs](/saved-jobs).
- Each schedule queues only one run. Its next ones are listed as missed.
- Rollouts pause before their next step and go on after the freeze.
- What you start by hand still runs, so that you can fix things. That includes **Run now** on Schedules, and all steps of a rollout that you start during the freeze.
- What is already running isn't stopped.
- Superusers can choose jobs that run anyway, such as checks that change nothing. If a rollout is among them, its steps are too.

For **maintenance windows**, freeze the time between them: if changes may only happen at night, freeze the day.

## Run a job after a push to Git

Under **Repeat**, choose **After a push or tag in Git**. After saving, the schedule shows an address and a secret. Add both to the webhook settings of the repository on your Git server. GitHub, GitLab, Gitea and Forgejo work.

The job can't use the branch directly. Instead, it asks for a value with **Ask for values when it runs…**, and the schedule answers with one of these:

| Write | To get |
| --- | --- |
| `{{ branch }}` | The branch that someone pushed to |
| `{{ tag }}` | The new tag |
| `{{ commit }}` | The full hash of the commit |
| `{{ repository }}` | The repository, such as `team/salt` |

### Show the result at the commit

Turn on **Report the result to Git** to mark the commit as pending, passed or failed on the Git server, with a link to the run.

1. Make an access token on your Git server that may write commit statuses, and add it under [Credentials](/credentials) as a **Git access token**.
2. In the schedule, enter the address of the repository and choose the token. If the server isn't allowed, an administrator has to add it to `playbooks.import_hosts`.
3. Press **Check access**, and save.

Everyone who can see the repository sees the result, but no output and no names of minions. To replace a failed mark, send the webhook again from the Git server; **Run now** doesn't report. If the commit shows nothing, the runs of the schedule say why.

### Example: one Salt environment per branch

A push to `dev` should run `state.apply saltenv=dev pillarenv=dev` on the web servers.

1. On [Saved jobs](/saved-jobs), choose **New job**, and write the command with a placeholder:

   ```
   salt 'web*' state.apply saltenv={{ env }} pillarenv={{ env }}
   ```

   For a saved inventory, write `salt --inventory 'Web servers' state.apply saltenv={{ env }} pillarenv={{ env }}` instead.
2. Choose **Ask for values when it runs…** and add a question with the variable `env` and the type **Text**. Make it required and give it the default `base`, so that the job also works when you run it by hand.
3. Save the job, then press **Schedule…** next to it.
4. Under **Repeat**, choose **After a push or tag in Git**, and then **A push to a branch**.
5. Under **Answers for the survey**, enter `{{ branch }}` for `env`.
6. Save, and add the address and secret to the repository.

This only works if the Salt master has an environment and a pillar environment with the same name as each branch. Whether it does depends on how your master is set up. A branch without one fails or applies nothing, so limit the branches to those that have one, with a pattern such as `main` or `release/*`.

### Example: prepare the master first

Some masters need a command before they see a new commit, for example `salt-run fileserver.update`. A [rollout](/saved-jobs) can run it first:

1. Save a job with that command.
2. Choose **New rollout**. Add that job as the first step, and the job from the example above as the second one.
3. Give the rollout the question `env`, as above. The rollout passes the answer on to every step that asks for `env`.
4. Schedule the rollout instead of the job, with `{{ branch }}` as the answer.

The second step only starts if the first one succeeded.

### Example: deploy a tagged version with a playbook

A new tag such as `v1.4.2` should run a playbook with `version=v1.4.2`.

1. Open the playbook, set it up under **Run Ansible**, and press **Save as job…**.
2. Choose **Ask for values when it runs…** and add the question `version`. The playbook gets the answer as the variable `version`.
3. Schedule the job with **After a push or tag in Git** and **A new tag**. To leave out other tags, enter `v*` as the pattern.
4. Enter `{{ tag }}` as the answer for `version`.

### Example: note which commit a minion has

```
salt 'web*' grains.setval deployed_commit {{ commit }}
```

Save this command with the question `commit`, and schedule it with `{{ commit }}` as the answer. `salt 'web*' grains.get deployed_commit` then tells which commit each minion got last.

### Good to know

- Anyone who can push to a matching branch starts the job, with your permissions. Choose the jobs and patterns with that in mind.
- Agartha refuses pushes whose branch, tag or repository has characters that a shell could act on, and lists them as missed. So does a push while the run before hasn't finished.
- Answers can mix text and placeholders, such as `release-{{ tag }}`.
- To stop a webhook for a while, edit the schedule and tick **Paused**. To end it, delete the schedule on [Schedules](/schedules), and remove the webhook from the repository too.
- If the secret leaked, edit the schedule and tick **Make a new address and secret**. Then update the repository.

## The Schedule switch on the Run page

The [Run](/run) page has a **Schedule** switch as well. It does something else: it stores the schedule on the minions themselves, with Salt's own scheduler.

| | Schedules page | Switch on the Run page |
| --- | --- | --- |
| Works for | Salt commands, `salt-run`, playbooks, rollouts | Salt commands on minions |
| Runs without Agartha and the Salt master | No | Yes |
| Listed under Schedules, with results and messages | Yes | No |

Use the Schedules page unless the job has to run while the minion is cut off from Salt.

## Why didn't it run?

- **Missed:** Agartha wasn't running at that time, or the run before hadn't finished. If another run of the job was in the way, the job says that new runs don't start then. A [change freeze](#change-freezes) can also be the reason.
- **Queued:** It waits for another run of the job, for a busy [runner](/help/devices#limit-what-a-runner-does-at-once), or for the end of a [change freeze](#change-freezes). The message tells which.
- **It isn't your job.** You can only schedule jobs that you own. Save a copy of a shared one first.
- **Someone else changed it.** Schedules use your permissions, so a job that someone else edited waits until you have looked at it and saved it again. The same goes for the latest version of a playbook that someone else saved. Use a fixed version, or save the playbook yourself.
- **You lost a permission.** Schedules use the Salt permissions that you have when the job runs. See [Permissions](/help/permissions).
