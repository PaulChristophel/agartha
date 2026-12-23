import { apiClient } from 'src/api/client.ts';

import { start, command } from './salt.ts';

// Salt fills in the grains. Sets dir to the folder where its pip puts commands.
const FIND_FOLDER = `python='{{ grains['pythonexecutable'] }}'
bin="\${python%/*}"
extras="\${bin%/*}/extras-{{ grains['pythonversion'][0] }}.{{ grains['pythonversion'][1] }}/bin"
dir=
for folder in "$extras" "$bin"; do
  if [ -x "$folder/ansible-playbook" ]; then dir="$folder"; break; fi
done
if [ -z "$dir" ]; then
  echo 'pip did not install the ansible-playbook command.' >&2
  exit 1
fi`;

// The path of the running minion, which is also that of its commands, decides what is left to do.
// The folder goes last on it, so that nothing in there replaces a command of the system.
const ADD_TO_PATH = `set -e
${FIND_FOLDER}
# Use the system's default locale rather than the one Salt sets here.
unset LANG LANGUAGE LC_ALL LC_CTYPE LC_COLLATE LC_MESSAGES LC_MONETARY LC_NUMERIC LC_TIME
unset LC_PAPER LC_NAME LC_ADDRESS LC_TELEPHONE LC_MEASUREMENT LC_IDENTIFICATION
"$dir/ansible-playbook" --version
case ":$PATH:" in *":$dir:"*) exit 0;; esac
if [ -d /run/systemd/system ] && systemctl cat salt-minion.service >/dev/null 2>&1; then
  others=$(printf '%s' "$PATH" | sed -e "s#:\${bin%/*}/extras-[0-9.]*/bin##g" -e 's/%/%%/g')
  mkdir -p /etc/systemd/system/salt-minion.service.d
  printf '%s\\n' '# Written by Agartha, so that Salt finds Ansible.' '[Service]' \\
    "Environment=\\"PATH=$others:$dir\\"" > /etc/systemd/system/salt-minion.service.d/agartha-ansible.conf
  systemctl daemon-reload
  # Earlier versions of Agartha linked the commands instead.
  for link in /usr/local/bin/ansible /usr/local/bin/ansible-*; do
    if [ -L "$link" ] && [ "$(readlink "$link")" = "$dir/\${link##*/}" ]; then rm "$link"; fi
  done
elif ! command -v ansible-playbook >/dev/null; then
  echo "The minion doesn't run as the systemd service salt-minion. Add $dir to its path and restart it." >&2
  exit 1
fi`;

// systemd waits with the restart, because it would stop this job before the minion reports back.
const RESTART = `set -e
${FIND_FOLDER}
case ":$PATH:" in *":$dir:"*) echo 'No restart needed.'; exit 0;; esac
[ -e /etc/systemd/system/salt-minion.service.d/agartha-ansible.conf ] || exit 0
systemd-run --on-active=10 systemctl restart salt-minion.service 2>&1
echo 'The minion restarts in 10 seconds.'`;

const script = (code: string) => code.replace(/^(?=.)/gm, ' '.repeat(10));

/**
 * Installs or updates Ansible with Salt's own pip. Salt doesn't search the folder that pip uses, so a
 * systemd drop-in adds it to the path of the minion's service, which then restarts. Where the folder
 * is on the path already, reloading the modules is enough. Steps that fail stop the run. The order is
 * explicit, because Salt doesn't keep that of states that come from a string, and 3008 crashes when a
 * requisite of such a state fails. The server makes sure that the address of the package index is safe
 * to put in a state.
 */
export const installStates = (pipIndex: string) => `{% if grains['os_family'] == 'Windows' %}
install_ansible:
  test.fail_without_changes:
    - name: Salt can't run Ansible playbooks on Windows.
{% else %}
install_ansible:
  pip.installed:
    - name: ansible
    - upgrade: True${
      pipIndex &&
      `
    - index_url: "${pipIndex}"`
    }
    - order: 1
    - failhard: True

add_to_path:
  cmd.run:
    - name: sh -c "$ADD_TO_PATH"
    - order: 2
    - failhard: True
    - env:
      - ADD_TO_PATH: |
${script(ADD_TO_PATH)}

load_ansible_module:
  saltutil.sync_modules:
    - refresh: True
    - order: 3
    - failhard: True

restart_minion:
  cmd.run:
    - name: sh -c "$RESTART"
    - order: 4
    - env:
      - RESTART: |
${script(RESTART)}
{% endif %}
`;

/** Starts the installation and returns its job ID. It can take minutes. */
export async function installAnsible(minions: string[]): Promise<string> {
  const { data } = await apiClient.get<{ pip_index: string }>('/api/v1/playbooks/package_index');
  const { jid } = await start(
    command({
      tgt: minions.join(','),
      tgtType: 'list',
      fun: 'state.template_str',
      args: [installStates(data.pip_index)],
    })
  );
  if (!jid) throw new Error('Salt did not start the installation.');
  return jid;
}
