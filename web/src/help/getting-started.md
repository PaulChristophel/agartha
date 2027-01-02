# Getting started

Agartha runs commands, Salt states and Ansible playbooks on your machines, and keeps the results. Machines that Salt manages are called **minions**.

## Run your first command

1. Open [Run](/run) and choose the **Formatted** tab.
2. Enter the ID of one of your minions as the target. [Minions](/minions) lists them.
3. Choose the function `test.ping`, which changes nothing, and press **Run**.

The answer appears on the same page. If you know Salt's command line, use the **CLI** tab instead: `salt 'web*' state.apply` works as you are used to.

For states, **Test only** is checked at first: Salt then shows what would change, without changing it. Uncheck it to apply the states for real. Other functions, such as `cmd.run`, can’t be tested and always run for real. Agartha asks first if a command would reach all minions or more than 50, unless it only reads, like `test.ping`.

## Run a playbook

1. On [Playbooks](/playbooks), choose **New playbook**. Write it there, upload it, or follow a branch in Git.
2. Save it, then choose where it runs. **On each minion** suits machines that Salt manages. **From a runner, on devices** is for [everything else](/help/devices).
3. Tick **Check only** the first time, to see what would change.

Playbooks that run on each minion need Ansible there. The page of the playbook shows which minions lack it, and can install it.

## Minions without an answer

A playbook leaves out minions that don't answer, and the run counts as failed. Two options on the page of the playbook can do more. Saved jobs, schedules and rollouts keep them.

- **Restart them with salt-ssh first** restarts the service `salt-minion` there and waits up to 90 seconds for an answer. It does so for a check too. Jobs that such a minion still works on may be interrupted.
- **Reach them over SSH instead** is for playbooks from the Salt master. Ansible then connects to these minions with SSH, and to the others through Salt as usual.

With both, only minions that don't answer after the restart are reached over SSH. Both need SSH access from the Salt master to the minions, which whoever looks after Salt has to set up.

- The restart uses the master's roster and its own SSH key. You need Salt's permission for `test.ping` and `service.restart` on these minions.
- The playbook uses the SSH key and the user of the credential that you choose, or else what SSH on the master uses by itself. It connects to the minion ID, so the master has to find the machine under that name. If the credential has another user than root, tasks use `become`, because they run as root through Salt too.
- The master has to know the host keys of the minions.

The run can succeed then, but its result still names these minions and says why a restart failed. Look after them: the next playbook may not reach them either.

## Save it as a job

Press **Save job** on the Run page, or **Save as job…** on a playbook. [Saved jobs](/saved-jobs) then has a **Run** button for it. A saved job can also:

- ask questions when it starts, like a survey in Tower. Choose **Ask for values when it runs…** when you edit it.
- be shared with everyone, or with a team that may use it or also change it.
- be one step of a **rollout**, which runs several jobs in order and stops when one fails. A step can wait for an approval, also from **someone other than whoever started the rollout**. For schedules and webhooks, that is the owner of the schedule. Whoever may edit the rollout can turn this off for later runs.

## Run it on a schedule

Choose **Schedule…** next to one of your own saved jobs, or **New schedule** on [Schedules](/schedules). A job can run once, repeatedly, or after a push to Git. You can get a message when it fails, if notifications are set up.

Scheduled jobs run with your permissions. That's why you can only schedule jobs that you own. [Scheduling](/help/scheduling) explains it for playbooks, Salt and `salt-run`.

## The dashboard

The **Dashboard**, the first page after you sign in, shows what needs you:

- **Waiting for you**: rollout steps that wait for your approval, and when they fail without it. Steps that need someone else’s approval show for the others, not for whoever started the rollout.
- **Open problems**: minions that don't conform or returned nothing for some days, keys that wait to be accepted, and functions that fail far more often than usual.
- **Recent failures**: your runs that failed in the last day, and the failed Salt returns then.
- **Coming up**: the next scheduled runs.
- **Quiet minions**: accepted minions that returned nothing for 3 days. They may be off or broken.
- **Devices**: devices that the last playbook couldn't reach or failed on, by device list.
- **Sync problems**: playbooks and device lists that couldn't get the latest from Git or their inventory plugin.
- **Recent activity**: the latest entries of the audit log, for superusers.
- **Expiring soon**: your API tokens that expire within a week.

Each card shows only what you may see. **Arrange** hides cards and changes their order. The choice is saved with your preferences, and cards added in later versions appear at the end.

## Watch events

**Watch live** on [Events](/events) shows new events as they arrive. **Pause** holds the list still, and tells how many events wait.

## Two-factor sign-in

If you sign in with a password, you can protect your account with a code from an authenticator app on your phone. Then a stolen password isn't enough.

1. On [Preferences](/preferences), choose **Set up** under **Two-factor sign-in** and enter your password.
2. Scan the QR code with the app, and enter the 6 digits that it shows.
3. Save the recovery codes, for example in a password manager. Each one signs you in once without the app.

From then on, signing in asks for a code after the password. Each code works once, so wait for the next one if you sign in twice in a row. If codes are refused, check that your phone sets its clock automatically.

- **New phone:** turn it off with a code from the old one, then set it up again. If your account needs a second factor, the button says **Change app** and the next sign-in sets it up.
- **Lost phone:** use a recovery code. Without one, ask a superuser to reset your second factor.
- CAS and OpenID Connect don't ask for this code. They may have their own.

## Save filters

[Functions](/functions) shows how often functions ran and failed on each day, for example to notice that more runners fail. Choose **All runners**, or any functions. You see it if you may read the jobs of all minions.

**Saved filters** on [Jobs](/jobs), [Returns](/returns), [Events](/events), [Minions](/minions) and [Conformity](/conformity) keeps filters under a name, such as “Failed gtad runs”. Set the filters, then choose **Save the current filters…**. You can share them with everyone or a team. Others see only the results that their own permissions allow.

“From” and “To” are left out unless you tick their box, because the dates would stay the same.

## Act on many minions

On [Minions](/minions), tick the box in the heading to select the page, then **Select all … that match** to select the minions of the other pages too. **Run Job** opens the Run page with all of them as the target. To delete them, choose the bin and type how many there are.

## Compare two minions

When a state works on one minion but not on another, compare them: tick both on [Minions](/minions) and choose **Compare two minions**, or choose **Compare with another minion** on the page of one. It shows where their grains, their pillar and their last highstates differ. Of lists, it shows only the items that one of them lacks.

## When something fails

- [Jobs](/jobs) lists what ran. Open a job to see the output of each minion.
- **Retry** on the page of a job runs it again on only the minions where it didn't work.
- A minion that didn't answer is usually off or can't reach Salt. Try `test.ping` on it.
- If you aren't allowed to do something, see [Permissions](/help/permissions).
