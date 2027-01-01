Jobs of salt-ssh no longer show as failed where they worked, also those from before the update.
**Run again** and **Save job** use salt-ssh again instead of looking for minions with these names, and
states that salt-ssh applied are shown like those of minions. Hosts where a state can't be rendered
now count as failed in runs with salt-ssh.
