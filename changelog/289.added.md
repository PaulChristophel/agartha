A schedule that a push or tag in Git starts can mark the commit as pending, passed or failed on GitHub,
GitLab, Gitea or Forgejo, with a link to the run. Turn on **Report the result to Git** in the schedule,
and choose a Git access token that may write commit statuses. The Git server must be listed in
`playbooks.import_hosts`.
