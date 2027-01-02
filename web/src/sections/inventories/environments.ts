import { apiClient } from 'src/api/client.ts';

import { start, command } from '../playbooks/salt.ts';

/** As the server checks it: the name of a folder in /opt/agartha/ansible on the runner. */
export const environmentValid = (name: string) => /^(?:[A-Za-z0-9][\w.-]{0,63})?$/.test(name);

/** The versions of ansible-core that Agartha installs, newest first. Their minor number decides the package. */
export const VERSIONS = ['2.22', '2.21', '2.20', '2.19', '2.18', '2.17', '2.16'];

// The package ansible 9 is for ansible-core 2.16, and both count up together.
const packageOf = (version: string) => `ansible==${Number(version.split('.')[1]) - 7}.*`;

/**
 * Installs a version of Ansible in a Python environment of its own, as a shell script.
 *
 * It takes the oldest Python that the version supports. Old versions of Ansible can break with a newer
 * one than they know, which pip doesn't notice, but their package lists those. A test playbook has to work before the
 * environment replaces an earlier one. Environments can't be moved, so each installation has a folder
 * of its own and the name is a link. The one before stays for playbooks that still use it. The server
 * makes sure that the address of the package index is safe here.
 */
export const installScript = (
  version: string,
  pipIndex: string
) => `# Agartha install Ansible ${version}
set -u
umask 022
home=/opt/agartha/ansible
name='${version}'
builds="$home/.builds"
if [ -e "$home/$name" ] && [ ! -L "$home/$name" ]; then
  echo "$home/$name was not installed by Agartha, so it stays as it is." >&2
  exit 1
fi
unset PYTHONHOME PYTHONPATH LANG LANGUAGE LC_ALL
export LC_ALL=C.UTF-8 ANSIBLE_NOCOLOR=1 ANSIBLE_STDOUT_CALLBACK=ansible.posix.json
mkdir -p "$builds" || exit 1
new="$builds/$name-$(date +%s)-$$"
trap 'rm -rf "$new" "$new.log" "$new.tried" "$new.yml" "$new.link"' EXIT
trap 'exit 1' INT TERM
echo '[{"hosts": "localhost", "connection": "local", "gather_facts": false, "tasks": [{"debug": {"msg": "agartha"}}]}]' > "$new.yml"
supported='
import sys
from importlib.metadata import metadata
python = "Python :: %d.%d" % sys.version_info[:2]
if not any(item.endswith(python) for item in metadata("ansible-core").get_all("Classifier")):
    sys.exit("This version of Ansible does not support this version of Python.")
'
build() {
  "$1" -m venv "$new" &&
    "$new/bin/python" -m pip install --quiet --disable-pip-version-check --no-cache-dir --only-binary :all:${
      pipIndex && ` --index-url '${pipIndex}'`
    } '${packageOf(version)}' &&
    "$new/bin/python" -c "$supported" &&
    "$new/bin/ansible-playbook" -i localhost, "$new.yml"
}
for python in python3.10 python3.11 python3.12 python3.13 python3.14 python3.15 python3 /opt/saltstack/salt/bin/python3; do
  command -v "$python" >/dev/null || continue
  rm -rf "$new"
  if build "$python" > "$new.log" 2>&1; then
    before=$(readlink "$home/$name" || true)
    ln -s ".builds/\${new##*/}" "$new.link" && mv -T "$new.link" "$home/$name" || exit 1
    for old in "$builds/$name-"*; do
      case "$old" in "$new"*|"$home/$before") ;; *) rm -rf "$old";; esac
    done
    "$home/$name/bin/ansible-playbook" --version
    trap - EXIT
    rm -f "$new.log" "$new.tried" "$new.yml"
    exit 0
  fi
  {
    echo "== $python can't run Ansible ${version}:"
    tail -n 5 "$new.log" | cut -c 1-300
  } >> "$new.tried"
done
cat "$new.tried" >&2
echo 'No Python on this runner fits. Install one that this version of Ansible supports, with its venv module.' >&2
exit 1`;

/** Starts the installation on a runner and returns its job ID. It can take minutes. */
export async function installEnvironment(runner: string, version: string): Promise<string> {
  const { data } = await apiClient.get<{ pip_index: string }>('/api/v1/playbooks/package_index');
  const { jid } = await start(
    command({
      tgt: runner,
      tgtType: 'list',
      fun: 'cmd.run_all',
      args: [installScript(version, data.pip_index)],
      kwargs: { shell: '/bin/sh', python_shell: true },
    })
  );
  if (!jid) throw new Error('Salt did not start the installation.');
  return jid;
}
