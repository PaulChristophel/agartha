/** Modules that people often run ad hoc. Any other can be typed in. */
export const MODULES = [
  'ansible.builtin.shell',
  'ansible.builtin.command',
  'ansible.builtin.raw',
  'ansible.builtin.ping',
  'ansible.builtin.setup',
  'ansible.builtin.service',
  'ansible.builtin.package',
  'ansible.builtin.apt',
  'ansible.builtin.dnf',
  'ansible.builtin.copy',
  'ansible.builtin.file',
  'ansible.builtin.reboot',
];

/** As the server checks it: a name such as shell or ansible.builtin.ping. */
export const moduleValid = (module: string) =>
  /^[A-Za-z_]\w*(?:\.[A-Za-z_]\w*){0,2}$/.test(module.trim());

export const limitValid = (limit: string) => /^[\w.,:*!&[\]-]*$/.test(limit.trim());
