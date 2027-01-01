# Permissions

**Salt decides what you can see and run, not Agartha.** If something is missing or refused, your Salt permissions are the first thing to check.

## Why don't I see a minion?

You see the minions that Salt lets you run something on, along with their jobs and results. If a minion isn't listed under [Minions](/minions), then:

- Salt doesn't let you manage it, or only lets you try it with functions such as `test.ping`, which may not be enough to see it, or
- it has never connected to Salt, or
- your permissions changed after you signed in. Sign out and in again, because Agartha reads them at sign-in.

[Events](/events) are only for people who can see all minions and jobs.

## Why is pillar hidden?

Pillar often holds secrets, so Agartha can be set up to show it only where Salt lets you read it yourself. You then need Salt's permission for a function such as `pillar.items` or `pillar.get` on that minion. `test.ping` isn't enough.

Without it:

- the **Pillar** tab of the minion and comparisons say that the pillar is hidden,
- [Minions](/minions) shows **Hidden** in pillar columns, and filters treat the pillar as missing,
- the results of `pillar.items` and similar commands are hidden, though you still see whether they succeeded,
- [Events](/events) and the tabs with other cached data of a minion are only there if you can read the pillar of all minions.

If you need it, [ask for access](#ask-for-access), then sign out and in again.

## Why can't I run this?

[Preferences](/preferences) lists what Salt lets you run, under **What I can run**.

Salt allows single functions on single minions. You may be able to use `test.ping` everywhere, but `state.apply` only on your own web servers.

| To do this | You need |
| --- | --- |
| Run a command | That function on those minions |
| Run a playbook on each minion | `ansible.playbooks` and `file.manage_file` |
| Run a project with several files | Also `file.find`, `hashutil.base64_decodefile` and `archive.unzip` |
| Use a project with a `requirements.yml` | Also `cmd.run_all` |
| Run a playbook from a runner | `test.ping` and `cmd.run_all` on the runner |
| Use credentials in a playbook | Also `state.single`, `saltutil.refresh_pillar` and `file.remove` |
<<<<<<< HEAD
| Restart minions that don't answer a playbook | Also `test.ping` and `service.restart` on those minions |
=======
| Make states from Agartha part of a highstate | `state.apply` on all of those minions |
| See the files of the Salt master | `file_roots.list_roots` and `file_roots.read` as wheel functions, or the same of `pillar_roots` |
>>>>>>> 622610a (feat: show and write Salt states and pillar)
| Delete minions | `key.delete` as a wheel function and the runner `cache.flush` |
| Run a playbook from the Salt master | The right to run any command, on the master and on all minions |

## Who can see what I save?

- Only you see what you save, until you share it with everyone or with a [team](/teams). Superusers can also see the names of all credentials, but not what is in them.
- A team can use it, or use and edit it. Only you can delete it, or a superuser once it is shared.
- Credentials can be shared for use, but nobody can read them afterwards, not even you.
- Sharing never gives anyone access to machines. Whoever runs your job needs Salt's permission for it. Teams can have such permissions too: superusers choose them on the [Teams](/teams) page, and the admins of a team decide who is in it.

## Why did my schedule stop?

Schedules run with your permissions, so nobody else may change what they do. If someone else edits the job, or an inventory it uses, it won't run on its own until you have looked at it and saved it again. [Scheduling](/help/scheduling#why-didnt-it-run) lists other reasons.

## Ask for access

Tell the people who look after Salt:

1. your username,
2. which minions, by name or pattern such as `web*`,
3. what you want to do, with the name of the function if the error shows one.

Then sign out and in again.
