Playbook runs can deal with minions that don't answer: restart their Salt minion with salt-ssh first, or, for
playbooks from the Salt master, reach them over SSH instead. Both are off by default and need SSH access from the
Salt master; see "Options of playbook runs" in the README.
