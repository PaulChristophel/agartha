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
| Devices are listed in | A device list in Agartha | The roster on the Salt master |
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
- Agartha doesn't change the roster. Whoever looks after the master adds the hosts there.
- Device lists can't be used with salt-ssh, and salt-ssh can't run in the background, in batches, or again on failed hosts.
- The hosts don't show up under [Minions](/minions), because they have no minion key.

## Set up a runner

You need help from whoever looks after Salt for this part.

1. Take a Linux machine or container that reaches your devices, and install a Salt minion on it.
2. Install Ansible and the OpenSSH client. If you sign in to devices with passwords and Ansible is older than ansible-core 2.19, install `sshpass` too.
3. Ask for the Salt permissions `test.ping` and `cmd.run_all` on the runner. To use credentials, you also need `saltutil.refresh_pillar`, `state.single` and `file.remove` there.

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
| The runner doesn't answer | Try `test.ping` on the runner on the [Run](/run) page |
