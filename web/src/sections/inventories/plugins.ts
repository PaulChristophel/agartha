interface Example {
  label: string;
  config: string;
  /** The environment variables that hold its secrets. */
  secrets: string;
}

/** Starting points for common sources. Any other plugin on the runner works too. */
export const EXAMPLES: Example[] = [
  {
    label: 'NetBox',
    secrets: 'NETBOX_TOKEN',
    config: `plugin: netbox.netbox.nb_inventory
api_endpoint: https://netbox.example.com
validate_certs: true
group_by:
  - device_roles
  - sites
query_filters:
  - status: active
`,
  },
  {
    label: 'VMware vSphere',
    secrets: 'VMWARE_USER and VMWARE_PASSWORD',
    config: `plugin: vmware.vmware.vms
hostname: vcenter.example.com
validate_certs: true
`,
  },
  {
    label: 'Proxmox',
    secrets: 'PROXMOX_USER, PROXMOX_TOKEN_ID and PROXMOX_TOKEN_SECRET',
    config: `plugin: community.proxmox.proxmox
url: https://proxmox.example.com:8006
validate_certs: true
want_facts: true
`,
  },
  {
    label: 'Amazon EC2',
    secrets: 'AWS_ACCESS_KEY_ID and AWS_SECRET_ACCESS_KEY',
    config: `plugin: amazon.aws.aws_ec2
regions:
  - us-east-1
filters:
  instance-state-name: running
keyed_groups:
  - key: tags.Role
    prefix: role
`,
  },
  {
    label: 'Microsoft Azure',
    secrets: 'AZURE_SUBSCRIPTION_ID, AZURE_TENANT, AZURE_CLIENT_ID and AZURE_SECRET',
    config: `plugin: azure.azcollection.azure_rm
auth_source: env
plain_host_names: true
keyed_groups:
  - key: location
    prefix: azure
`,
  },
  {
    label: 'Foreman or Red Hat Satellite',
    secrets: 'FOREMAN_USER and FOREMAN_PASSWORD',
    config: `plugin: theforeman.foreman.foreman
url: https://foreman.example.com
validate_certs: true
`,
  },
  {
    label: 'Network scan (nmap on the runner)',
    secrets: '',
    config: `plugin: community.general.nmap
address: 192.0.2.0/24
strict: false
open: true
port: 22
`,
  },
];

export const INTERVALS: [number, string][] = [
  [15, 'every 15 minutes'],
  [60, 'every hour'],
  [360, 'every 6 hours'],
  [1440, 'every day'],
];

/** How often the server runs a plugin, in words. */
export const every = (minutes: number) =>
  INTERVALS.find(([value]) => value === minutes)?.[1] ?? `every ${minutes} minutes`;
