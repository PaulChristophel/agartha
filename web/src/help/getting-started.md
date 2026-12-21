# Getting started

Agartha runs commands, Salt states and Ansible playbooks on your machines, and keeps the results. Machines that Salt manages are called **minions**.

## Run your first command

1. Open [Run](/run) and choose the **Formatted** tab.
2. Enter the ID of one of your minions as the target. [Minions](/minions) lists them.
3. Choose the function `test.ping`, which changes nothing, and press **Run**.

The answer appears on the same page. If you know Salt's command line, use the **CLI** tab instead: `salt 'web*' state.apply` works as you are used to.

**Test** runs a state without changing anything, and shows what it would change. Use it before you apply states for real.

## Run a playbook

1. On [Playbooks](/playbooks), choose **New playbook**. Write it there, upload it, or follow a branch in Git.
2. Save it, then choose where it runs. **On each minion** suits machines that Salt manages. **From a runner, on devices** is for [everything else](/help/devices).
3. Tick **Check only** the first time, to see what would change.

Playbooks that run on each minion need Ansible there. The page of the playbook shows which minions lack it, and can install it.

## Save it as a job

Press **Save job** on the Run page, or **Save as job…** on a playbook. [Saved jobs](/saved-jobs) then has a **Run** button for it. A saved job can also:

- ask questions when it starts, like a survey in Tower. Choose **Ask for values when it runs…** when you edit it.
- be shared with everyone, or with a team that may use it or also change it.
- be one step of a **rollout**, which runs several jobs in order and stops when one fails.

## Run it on a schedule

Choose **Schedule…** next to one of your own saved jobs, or **New schedule** on [Schedules](/schedules). A job can run once, repeatedly, or after a push to Git. You can get a message when it fails, if notifications are set up.

Scheduled jobs run with your permissions. That's why you can only schedule jobs that you own. [Scheduling](/help/scheduling) explains it for playbooks, Salt and `salt-run`.

## When something fails

- [Jobs](/jobs) lists what ran. Open a job to see the output of each minion.
- **Retry** on the page of a job runs it again on only the minions where it didn't work.
- A minion that didn't answer is usually off or can't reach Salt. Try `test.ping` on it.
- If you aren't allowed to do something, see [Permissions](/help/permissions).
