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

Under **Repeat**, choose once, every hour, every day, days of the week, every month, or a cron expression. **After a push or tag in Git** starts the job when something changes in a repository instead.

- **Time zone** decides what 02:00 means. Check it before you save.
- **Time limit** decides when missing results count as a failure. It doesn't stop the job.
- **Notify** sends a message after a failure or after every run, if notifications are set up.
- If the job asks for values, the schedule keeps the answers.

[Schedules](/schedules) shows when each job runs next and how the last runs went. You can pause a schedule there.

## The Schedule switch on the Run page

The [Run](/run) page has a **Schedule** switch as well. It does something else: it stores the schedule on the minions themselves, with Salt's own scheduler.

| | Schedules page | Switch on the Run page |
| --- | --- | --- |
| Works for | Salt commands, `salt-run`, playbooks, rollouts | Salt commands on minions |
| Runs without Agartha and the Salt master | No | Yes |
| Listed under Schedules, with results and messages | Yes | No |

Use the Schedules page unless the job has to run while the minion is cut off from Salt.

## Why didn't it run?

- **Missed:** Agartha wasn't running at that time, or the run before hadn't finished.
- **It isn't your job.** You can only schedule jobs that you own. Save a copy of a shared one first.
- **Someone else changed it.** Schedules use your permissions, so a job that someone else edited waits until you have looked at it and saved it again. The same goes for the latest version of a playbook that someone else saved. Use a fixed version, or save the playbook yourself.
- **You lost a permission.** Schedules use the Salt permissions that you have when the job runs. See [Permissions](/help/permissions).
