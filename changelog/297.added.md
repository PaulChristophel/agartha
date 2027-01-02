The result of a playbook run, the history and rollouts name the minions that didn't answer until they were restarted,
or that Ansible reaches over SSH instead, and say why a restart failed. The API returns them as `recovered`. As with
every update, `agartha migrate` adds the column that this needs.
