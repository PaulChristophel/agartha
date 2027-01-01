# Coming from Tower

Most of what you know from Ansible Tower or AWX is here under another name.

## What is called what

| In Tower | In Agartha | What's different |
| --- | --- | --- |
| Job template | [Saved job](/saved-jobs) | Also holds plain Salt commands |
| Project | [Playbook](/playbooks) | Can follow a branch in Git, or be edited here |
| Inventory | [Inventory](/inventories) | A named group of minions, or a **device list** |
| Smart inventory | Device list with **Chosen from other lists** | Filters on names, groups, variables and facts |
| Dynamic inventory | **Fill from another system…** on a device list | Uses the same Ansible plugins |
| Workflow | **Rollout** in Saved jobs | Steps can branch, wait and ask for an approval, which times out as failed and can need someone other than whoever started the rollout |
| Workflow visualizer | The graph in the rollout's dialog | Click **+** to add a step, drag it onto another step to link them, click a line to change it |
| Survey | **Ask for values when it runs…** | |
| Schedule | [Schedule](/schedules) | Runs with your own permissions |
| Webhook | **After a push or tag in Git** in a schedule | |
| Credential | [Credential](/credentials) | Never shown again once it is saved |
| Credential type | Credential type on [Administration](/admin) | Fields, then variables, environment variables and files with `{{ field }}` templates |
| Execution node | **Runner** | An ordinary Salt minion that has Ansible |
| Execution environment | The Ansible on the runner | Each group can have a runner with the version it needs |
| Organization, team | [Team](/teams) | Shares things, but grants no access to machines |
| Ad hoc command | **Run a command** on a device list | For minions, run Salt commands on the Run page instead |
| Relaunch on failed hosts | **Retry** on the page of a job | Works for Salt commands too |
| Host facts, host summaries | **Last playbook** on a device list, hosts in the runs of a saved job | Facts are kept for devices; minions have Salt's grains instead |

## What works differently

- **Salt decides who may run what where.** Sharing a job with someone doesn't let them run it on machines that Salt keeps from them. See [Permissions](/help/permissions).
- **There are two ways to reach a machine.** With a Salt minion on it, you need no SSH keys at all. Without one, a runner connects to it over SSH, as Tower does.
- **A cleanup step doesn't hide a failure.** In Tower, a workflow counts a failure as handled when any step follows it. Here, only a step that runs *because of* the failure does that.
- **The runner takes the place of execution environments.** A playbook uses the Ansible that is installed where it runs. A group that needs another version, even an old one, [sets up its own runner](/help/devices#set-up-a-runner) and installs that version there. If it needs several versions, it uses several runners, each with its own device list. Collections and roles in the `requirements.yml` of a project are installed for each project.

## Import from Tower

Agartha can take over inventories, job templates and their surveys from Tower, AWX or the Automation Controller:

1. Someone with access to Tower runs `awx export > tower.json` with its command line tool.
2. In Agartha, make sure that each playbook of the job templates [follows its file in Git](/playbooks), and that there is a [credential](/credentials) of the same name for each one in Tower.
3. On [Saved jobs](/saved-jobs), choose **Import file** and pick the file. Enter the [runner](/help/devices#set-up-a-runner) that reaches the hosts.
4. Read what will be left out and why, and press **Import**. Add what is missing and import the same file again as often as you like. What is here already stays as it is.

| In Tower | Becomes |
| --- | --- |
| Inventory with its hosts, groups and variables | A device list. Passwords and hosts that are turned off are left out |
| Job template with its survey | A saved job that runs from the runner |
| Schedules, webhooks, notifications | Nothing yet. The import tells which jobs have them |
| Workflows, smart inventories | Nothing yet |

The file holds no secrets that Tower keeps encrypted, but passwords in plain variables are in it. Delete it when you are done.

## Move a project over by hand

1. **Bring the playbooks.** Create a [playbook](/playbooks) and choose **Follow a Git repository…** there. If the repository is private, first add a Git access token or an SSH key under [Credentials](/credentials).
2. **Bring the inventory.** On [Inventories](/inventories), choose **New device list** and import the file. INI, YAML and JSON work. Passwords are left out on purpose.
3. **Create the credentials again.** Tower doesn't give out its secrets, so you need the originals.
4. **Test the connection** on the page of the device list, and trust the SSH keys of the devices.
5. **Run the playbook with Check only,** and compare the result with what Tower shows.
6. **Save it as a job.** Add the survey and the schedule, and only then turn off the schedule in Tower, so that nothing runs twice.

Start with one small project that can't do much harm.
