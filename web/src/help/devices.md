# Devices without Salt

Some things can't run a Salt minion: small boards, network gear, or machines where nobody may install anything. Ansible can still manage them through a **runner**.

## How it works

A runner is an ordinary Linux machine with a Salt minion and Ansible that can reach your devices. Agartha tells the runner what to do, and the runner connects to the devices over SSH. Neither Agartha nor the Salt master needs access to them.

Give each group its own runner. Whoever may run commands on a runner can read the credentials that are used there.

## Runner or salt-ssh?

Salt has its own way to manage machines without a minion: salt-ssh. Agartha can use both.

| | Ansible from a runner | salt-ssh |
| --- | --- | --- |
| Connects from | A runner near the devices | The Salt master |
| Devices are listed in | A device list in Agartha | The roster on the Salt master, or a device list in Agartha |
| Runs | Ansible playbooks | Salt commands and states |
| The devices need | SSH, and Python for most modules | SSH and Python |

Use a runner when the master can't reach the devices, when Python is missing on them, or when you already have Ansible playbooks for them. Use salt-ssh when the master can reach them and you want to manage them with Salt states.

### Use salt-ssh

Choose **SSH (salt-ssh)** as the client on the [Run](/run) page, or write the command in the **CLI** tab:

```
salt-ssh 'pi*' test.ping
```

Saved jobs and schedules can use it as well. The target names hosts in the master's roster, not minions.

Good to know:

- The Salt master has to allow it: `ssh` must be listed in `netapi_enable_clients` in its configuration.
- Salt checks your permissions for the function and the target, as for other commands. Ask whoever looks after Salt if it refuses.
- salt-ssh can't run in the background or in batches. The page waits until all hosts are done.
- Its jobs are under [Jobs](/jobs) like all others, marked with salt-ssh. Choose it under **Ran through** to see only these. Open a job to run it again, or only on the hosts where it failed.
- Salt stores the user that the master runs as for these jobs. Agartha shows who started them instead if they were started in Agartha.
- The hosts don't show up under [Minions](/minions), because they have no minion key.

### Offer a device list to salt-ssh

A superuser can give salt-ssh the devices of a device list, so that they don't have to be listed in the roster as well:

1. Open the list under [Inventories](/inventories) and switch on **Offer to salt-ssh**.
2. Save it. salt-ssh finds the devices by their names from then on, such as `salt-ssh 'pi*' test.ping`.

The Salt master needs the agartha roster module for this, set up as the README of Agartha explains under “salt-ssh and device lists”.

Good to know:

- salt-ssh gets the name, address, port and user of each device. It signs in with the master's own SSH key or what the master's `roster_defaults` say, not with credentials from Agartha.
- The master checks host keys as usual, in its own `known_hosts`. The keys trusted in Agartha are only for the runner.
- A device with the name of a minion is left out, so that salt-ssh never reaches another machine under a minion's name. If two offered lists have a device with the same name, the older list wins.
- While a list is offered, only superusers can change it, because its addresses decide where the master connects. If it follows a Git repository or another system, whoever can change that can change the addresses too.
- Commands that target a device list still use the runner. To reach offered devices with salt-ssh, target them by name, or choose **Run with salt-ssh** on the page of the list, which fills in the names.

## Set up a runner

You need help from whoever looks after Salt for this part.

1. Take a Linux machine or container that reaches your devices, and install a Salt minion on it.
2. Install Ansible and the OpenSSH client. If you sign in to devices with passwords and Ansible is older than ansible-core 2.19, install `sshpass` too.
   - The package `ansible` has all that Agartha needs. With `ansible-core` alone, also install the collection `ansible.posix`, for all users: `ansible-galaxy collection install ansible.posix -p /usr/share/ansible/collections`.
   - Use ansible-core 2.16 or later. A runner can [have several versions](#use-several-versions-of-ansible).
3. Ask for the Salt permissions `test.ping` and `cmd.run_all` on the runner. To use credentials, you also need `saltutil.refresh_pillar`, `state.single` and `file.remove` there.
4. Once you have a device list with the runner, press **Check runner** on its page. It shows the versions of Ansible and Python there, runs a small test playbook on the runner itself, and tells you what is missing.

## Use several versions of Ansible

New versions of Ansible can't manage devices with an old Python. RHEL 8 and its relatives, for example, need ansible-core 2.16. A runner can keep such a version next to its default one.

1. On the page of the device list, choose the version under **Another Ansible version** and press **Install on the runner**. The runner needs a Python that this version supports: for ansible-core 2.16, that is Python 3.10 to 3.12.
2. Enter the version, such as `2.16`, as **Ansible environment** when you run a playbook or a command on the devices. Saved jobs keep it.

Empty means the runner's default. **Check runner** lists the versions that the runner has. Connection tests and inventory plugins always use the default, so the runner needs that too.

## Add your devices

1. On [Inventories](/inventories), choose **New device list** and enter the minion ID of the runner.
2. Add the devices one by one, or import an Ansible inventory.
3. Under [Credentials](/credentials), add an SSH private key, or a **Device login** with a user and password.

Don't put passwords in the variables of a list. Everyone who can use the list sees them.

## Trust the SSH keys

Press **Test connection**. It shows which devices the runner reaches, and the fingerprint of the key that each one answers with. Compare them with what you expect, trust them, and test again.

Ansible refuses a device that suddenly shows another key. That is normal after you reinstall it: test the connection again and trust the new key. If you didn't reinstall it, find out why before you trust it.

## Run a playbook on them

Open the [playbook](/playbooks), choose **From a runner, on devices** and pick your list. **Limit** takes a name or a group if you only want some of the devices.

## Choose devices with a filter

A **smart list** has no devices of its own. Its filter chooses them from other device lists each time it is used, so it follows their changes. Choose **Chosen from other lists** when you create a device list, and fill in any of these; a device has to match all of them:

| Part | Example | Matches |
| --- | --- | --- |
| Look in | Lobby, Labs | Only these lists; empty for all you can use |
| Names | `pi-*, kiosk-?` | Any of the patterns |
| Groups | `displays` | Devices in the group, or in a group inside it |
| Variables | `site = lobby` | As the device gets them from its list, groups and itself |
| Facts | `ansible_architecture = aarch64` | From the last playbook that gathered facts there; `default_ipv4.address = 10.1.*` reaches inside |

Patterns take `*` and `?`. The page shows the devices that the filter finds while you type.

Each list that devices come from becomes a group named `list_` and the name of the list, such as `list_lobby`. It holds the variables that the list sets for all of its devices, and **Limit** takes it too. The groups of the lists come along. If two lists have a device of the same name, the older list wins.

A smart list finds devices among the lists that *whoever uses it* may use, so sharing it shares no devices. Schedules, webhooks and API tokens only take devices from lists that they could use on their own. How playbooks went and the facts they gathered are kept with the list that each device comes from. A smart list has its own runner, which has to reach all the devices it finds, and it can't be offered to salt-ssh.

## Run a command on them

For a quick look or a one-off fix, **Run a command** on the device list runs one Ansible module on its devices, as the `ansible` command does, without writing a playbook. Pick a module and type its arguments:

| Module | Arguments | What it does |
| --- | --- | --- |
| `ansible.builtin.shell` | `uptime` | Runs a shell command |
| `ansible.builtin.raw` | `cat /etc/os-release` | Works without Python on the device |
| `ansible.builtin.ping` | | Checks that Ansible can work there |
| `ansible.builtin.service` | `name=nginx state=restarted` | Takes `key=value` pairs, like most modules |

**Limit** takes names or groups, **As root** uses `become`, with the become password of a device login credential if sudo asks for one, and **Check only** reports what would change. The output shows like that of a playbook, and the run counts for **Last playbook** too. Salt has to let you run commands on the runner, the same as for playbooks from it.

## Limit what a runner does at once

A small runner, such as a Raspberry Pi, can only take so many playbooks. Set **Playbooks at once** on the device list. While the runner works on that many, for this list or others, more playbooks on this list are queued. They start in the order in which they came, and [Saved jobs](/saved-jobs) lists them until then. Give all lists of a runner the same limit, unless some should wait sooner than others. Single commands and connection tests always start right away.

## See how each device is doing

After a playbook from a runner, **Last playbook** on the device list shows how it went on each device: Ok, Changed, Failed or Unreachable. Click it for the counts of that run and the facts that Ansible gathered there: system, kernel, architecture, memory, address and the rest under **All facts**. Facts come from `gather_facts`, which playbooks do by default, or the `setup` module, and stay until a later run gathers them again. The environment of the shell is left out, and so is anything that `set_fact` sets, since those can hold secrets.

Everyone who can use the device list sees this. The runs of saved jobs show the same counts for every host, whether a playbook ran on minions, on the master or from a runner.

## Raspberry Pi

Works like any other Linux machine. Turn on SSH, and add the Pi with its address and user. Raspberry Pi OS comes with Python, which most Ansible modules need.

A Pi can also be a runner for the boards connected to it, if a Salt minion runs on it.

## Arduino and other boards without SSH

Nothing can connect to such a board directly. Add the computer that it is plugged into, and let the playbook call the tool that writes to the board there, for example `arduino-cli`. If the board is plugged into the runner itself, use `hosts: localhost` in the playbook.

## If a device doesn't work

| What you see | What to try |
| --- | --- |
| Unreachable | Check the address, the port and whether the runner may connect to it |
| Host key verification failed | [Trust its SSH key](#trust-the-ssh-keys) |
| Permission denied | Check the user, and that its public key is on the device |
| Python not found | Install Python on the device, or use the `raw` module, which needs none |
| Python is too old | Use [an older Ansible](#use-several-versions-of-ansible), or install a newer Python on the device, such as `python3.12`. Ansible finds it by itself. The variable `ansible_python_interpreter` can name one in another place |
| The runner doesn't answer | Try `test.ping` on the runner on the [Run](/run) page |
