# States and pillar

[States](/states) and [Pillar](/pillar) show what the Salt master has, and let you write your own.

## What the master has

**On the Salt master** lists the files in the `file_roots` or `pillar_roots`, and shows those that are text. You can't change them there.

- Salt decides whether you may see them. States need the wheel functions `file_roots.list_roots` and `file_roots.read`, and pillar needs `pillar_roots.list_roots` and `pillar_roots.read`.
- You also need to be able to read the pillar of all minions to see pillar files.
- If several folders have the same file, you see each of them. Salt uses the first.
- What the master gets straight from Git isn't listed, and neither are folders behind symbolic links.
- State files that are symbolic links out of their folder in `file_roots` are listed, but Salt doesn't show what is in them. Minions can still get them.

## Write your own

**Written in Agartha** has what you and others wrote. As with playbooks, each save with other files makes a new version, and you can share it with everyone or with [teams](/teams).

Salt only gets it after you turn on **Offer to the Salt master**, and only if the people who look after Salt have set up the master for it.

The name and the environment can't be changed later. After you delete something, nobody but you or a superuser can use its name again, because Salt may still refer to it.

## Use your states

The states named `web` have their start in `init.sls`. Apply them with:

```
state.apply agartha_states.web
```

The master notices new states and changes within about 10 seconds. Before that, it says that no matching sls was found.

Another file, such as `nginx.sls`, is `agartha_states.web.nginx`. In the states themselves, `include: [.nginx]` is enough.

States can also be named in the `top.sls` of the master, or be [part of the highstate](#add-states-to-the-highstate).

**All minions can read these files**, as with everything on Salt's file server. Don't put passwords in them.

## Add states to the highstate

Under **Part of the highstate of**, [choose minions](#choose-minions). Each highstate of these minions then applies your states too, also scheduled ones, besides what the top files of the master say.

- Salt must let you run `state.apply` on all of these minions.
- Whoever changes the files later needs that too. If a team edits your states, someone without it can't save new files while they are offered.
- The states need an `init.sls`.
- Try them with a test first: **Apply to minions…** opens the Run page with `test=True`.

To take them out of the highstate, remove the minions. This doesn't undo what the states did.

## Choose minions

Minions that match any of the targets or inventories get the states or pillar. **Match by** says what you enter:

- **ID or pattern**, such as `web1` or `web*`, or a **List of IDs**, such as `web1,db1`
- **Grain**, such as `os:Ubuntu`
- **Pillar**, such as `role:web`
- **Subnet or IP address**, such as `192.168.1.0/24`
- **Nodegroup** or **Range cluster**, which the Salt master must have
- IDs, grains and pillar also with a **regular expression**
- **Compound**, which combines them, such as `G@os:Ubuntu and not web1`

You can only choose what your Salt permissions cover: single minions, a target from your permissions, or a part of that, such as `web* and G@os:Ubuntu` if you have `web*`.

With **Inventories**, the minions follow the [inventory](/inventories) when it changes. If whoever changes it has no permission for its new target, the old one stays, and the page says so.

Minions set their own grains. Don't choose the minions for confidential pillar by grain or subnet.

## Use environments

An environment keeps states and pillar apart, such as `dev` and `prod`. Salt calls it `saltenv` for states and `pillarenv` for pillar. Choose it when you make new ones. `base` is the usual one.

Different environments can have states or pillar with the same name. So you can change `web` in `dev`, try it on a few minions, and then bring it to `prod` with **Copy to another environment**. If `prod` has it already, download the files and upload them there.

Apply states of another environment with:

```
state.apply agartha_states.web saltenv=dev
```

A highstate applies the states of all environments that were chosen for the minion, unless the minion is set to one environment.

With pillar it is the same: a minion that is set to one `pillarenv` only gets the pillar of that one. Other minions get the pillar of all environments. If several have the same name, Salt puts them together, and the values of `base` yield to those of the others.

## Add other files

Use **Upload files** for what your states install, such as a logo, a certificate or a small program. It doesn't have to be text. A file may have up to 2 MB, and all files together 5 MB compressed.

```yaml
/usr/share/web/logo.png:
  file.managed:
    - source: salt://agartha_states/web/files/logo.png
```

With `salt://{{ tpldir }}/files/logo.png`, a copy with another name works too.

You can upload a zip file to add many files at once. Agartha unpacks it, unless you turn that off.

## Use your pillar

[Choose the minions](#choose-minions). They get the pillar named `web` under `agartha_pillar:web`:

```
{{ pillar['agartha_pillar']['web']['port'] }}
```

- Pillar is plain YAML. Templates don't work in it, because they would run on the Salt master.
- Minions notice a change when their pillar is refreshed, such as with `saltutil.refresh_pillar` or the next `state.apply`.
- Whoever can see it in Agartha can read it. Keep passwords in [credentials](/credentials).
