type Facts = Record<string, unknown>;

const text = (value: unknown) =>
  typeof value === 'string' || typeof value === 'number' ? String(value) : '';
const nested = (facts: Facts, ...path: string[]) =>
  path.reduce<unknown>(
    (value, key) =>
      value && typeof value === 'object' ? (value as Record<string, unknown>)[key] : undefined,
    facts
  );

/** The facts most people look for first. */
export function highlights(facts: Facts): [string, string][] {
  const memory = Number(facts.ansible_memtotal_mb);
  const uptime = Number(facts.ansible_uptime_seconds);
  const rows: [string, string][] = [
    ['Host name', text(facts.ansible_fqdn) || text(facts.ansible_hostname)],
    [
      'System',
      [facts.ansible_distribution, facts.ansible_distribution_version].map(text).join(' ').trim(),
    ],
    ['Kernel', text(facts.ansible_kernel)],
    ['Architecture', text(facts.ansible_architecture)],
    ['Model', text(facts.ansible_product_name) || text(nested(facts, 'ansible_devicetree_model'))],
    ['Processors', text(facts.ansible_processor_vcpus) || text(facts.ansible_processor_count)],
    ['Memory', memory > 0 ? `${memory} MB` : ''],
    ['Address', text(nested(facts, 'ansible_default_ipv4', 'address'))],
    ['Python', text(nested(facts, 'ansible_python', 'executable'))],
    ['Up for', uptime > 0 ? `${Math.floor(uptime / 86_400)} days` : ''],
  ];
  return rows.filter(([, value]) => value !== '');
}
