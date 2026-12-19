import { send, command } from './salt.ts';

/**
 * Installs or updates Ansible with Salt's own pip. Salt doesn't search the folder that pip uses, so
 * the commands are linked into /usr/local/bin. The last state makes the running minion load its
 * ansible module. Steps that fail stop the run. The order is explicit, because Salt doesn't keep that of
 * states that come from a string, and 3008 crashes when a requisite of such a state fails.
 */
export const INSTALL_STATES = `{% if grains['os_family'] == 'Windows' %}
install_ansible:
  test.fail_without_changes:
    - name: Salt can't run Ansible playbooks on Windows.
{% else %}
install_ansible:
  pip.installed:
    - name: ansible
    - upgrade: True
    - order: 1
    - failhard: True

link_commands:
  cmd.run:
    - name: sh -c "$LINK_COMMANDS"
    - order: 2
    - failhard: True
    - env:
      - LINK_COMMANDS: |
          # Check the commands with the system's default locale rather than the one Salt sets here.
          unset LANG LANGUAGE LC_ALL LC_CTYPE LC_COLLATE LC_MESSAGES LC_MONETARY LC_NUMERIC LC_TIME
          unset LC_PAPER LC_NAME LC_ADDRESS LC_TELEPHONE LC_MEASUREMENT LC_IDENTIFICATION
          python='{{ grains['pythonexecutable'] }}'
          bin="\${python%/*}"
          extras="\${bin%/*}/extras-{{ grains['pythonversion'][0] }}.{{ grains['pythonversion'][1] }}/bin"
          for dir in "$extras" "$bin"; do
            [ -x "$dir/ansible-playbook" ] || continue
            mkdir -p /usr/local/bin
            for file in "$dir"/ansible "$dir"/ansible-*; do
              link="/usr/local/bin/\${file##*/}"
              if [ -e "$link" ] && [ ! -L "$link" ]; then continue; fi
              ln -sfn "$file" "$link" || exit 1
            done
            exec "$dir/ansible-playbook" --version
          done
          echo 'pip did not install the ansible-playbook command.' >&2
          exit 1

load_ansible_module:
  saltutil.sync_modules:
    - refresh: True
    - order: 3
{% endif %}
`;

/** Starts the installation and returns its job ID. It can take minutes. */
export async function installAnsible(minions: string[]): Promise<string> {
  const returned = await send(
    command({
      async: true,
      tgt: minions.join(','),
      tgtType: 'list',
      fun: 'state.template_str',
      args: [INSTALL_STATES],
    })
  );
  if (typeof returned.jid !== 'string') throw new Error('Salt did not start the installation.');
  return returned.jid;
}
