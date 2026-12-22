# Credentials

[Credentials](/credentials) hold the secrets of playbooks. Agartha encrypts them and never shows them again. Ansible gets them for a run, but Salt never keeps them in its jobs or events. Share a credential to let others use it, not read it.

## The kinds

| Kind | What the playbook gets |
| --- | --- |
| Secret variables | The variables, which win over others with the same name |
| Ansible Vault password | Files encrypted with `ansible-vault` can be read |
| SSH private key | Ansible's SSH connections use it; its file is in `agartha_ssh_key_file` |
| Device login | A user and passwords for devices, in runs from a runner |
| Git access token | A variable with the token, for tasks that fetch from Git |
| Sign-in to HashiCorp Vault or 1Password | Nothing: other credentials take their secrets from it |

Any credential except a sign-in can take its secret from a secret store instead of Agartha. Choose the sign-in under **Secret** and say where the secret is.

## Define your own kinds

When a service needs something that the kinds above don't cover, a superuser can define a **credential type** on the [Administration](/admin) page, under **Credential types**. Everyone can then create credentials of that type on the [Credentials](/credentials) page.

A type has **fields**, which are the values that its credentials hold. Each field has an ID, such as `token`, and a label. Secret fields are encrypted and never shown again; the others are shown to whoever may edit the credential. Optional fields may stay empty.

A type then says where the values go, as YAML. `{{ token }}` stands for the value of the field `token`:

```yaml
variables:
  example_url: "{{ url }}"
  example_auth: "Bearer {{ token }}"
environment:
  EXAMPLE_TOKEN: "{{ token }}"
files:
  example_config_file: |
    [example]
    url = {{ url }}
    token = {{ token }}
```

- **variables** become extra variables of the playbook, like secret variables.
- **environment** sets environment variables of `ansible-playbook`, which modules on the controller and inventory plugins read. Only runs from the Salt master or a runner can use them.
- **files** are written for the run and deleted afterwards. The variable named gets the path of the file.

Put templates in quotes, because YAML reads `{` as the start of a mapping. Templates can only use fields; Ansible's own templates aren't allowed, and neither are values that look like one.

A type can't be deleted while credentials have it. When a type changes, its credentials keep their values. If it gains a required field, runs with credentials that lack it fail until someone fills it in.
