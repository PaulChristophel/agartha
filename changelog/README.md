# Changelog fragments

Each pull request that changes what users, operators or API clients see adds a fragment here. When a
release is made, the fragments are gathered into [CHANGELOG.md](../CHANGELOG.md) and removed. This is
how Salt keeps its changelog, with towncrier.

Name a fragment `NAME.TYPE.md`:

- `NAME` is the pull request's number, such as `250`, which links the entry to it. Before the pull
  request exists, use a short name such as `update-check`, and rename it once you know the number.
  Several fragments can share a number: `250.added.md` and `250.fixed.md`.
- `TYPE` is one of:

  | Type         | For                                                   |
  | ------------ | ----------------------------------------------------- |
  | `upgrade`    | what administrators must do before or after updating  |
  | `removed`    | features, settings or API endpoints taken away        |
  | `deprecated` | what still works but will be removed                  |
  | `changed`    | behaviour that works differently now                  |
  | `fixed`      | bugs                                                  |
  | `added`      | new features, settings and API endpoints              |
  | `security`   | fixes for vulnerabilities and hardening               |

Write one or two sentences for someone deciding whether to upgrade, not a commit subject: say what is
different for them and, where it matters, what they need to do. Markdown is fine.

```markdown
The overview says when a newer release of Agartha is out, and the new Changelog page shows what
changed in it. Set `updates.check: false` where Agartha can't reach GitHub.
```

An `upgrade` fragment is shown first, under **Upgrade Notes**, in the changelog and the GitHub
release. Say exactly what to do and when, such as "Set `session.key` in config.yaml before you start
this version." If the update breaks something that worked, also mark the commit `BREAKING CHANGE:`,
so that Release Please proposes the right version.

Changes nobody outside the project notices, such as tests, CI or refactoring, need no fragment.
Dependency updates need none either: a release without fragments says "Updated dependencies."

A check fails pull requests that have `feat:` or `fix:` commits but no fragment. If nobody outside the
project notices such a change, add the label `no changelog` to the pull request.

Check your fragments and see the section they would make:

```bash
go run ./server/changelog/cmd/changelog check
go run ./server/changelog/cmd/changelog draft
```
