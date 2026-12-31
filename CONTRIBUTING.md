# Contributing to Agartha
We love your input! We want to make contributing to this project as easy and transparent as possible, whether it's:

- Reporting a bug
- Discussing the current state of the code
- Submitting a fix
- Proposing new features
- Becoming a maintainer

## We Develop with GitHub
We use GitHub to host code, track issues and feature requests, and accept pull requests.

## We Use [Github Flow](https://guides.github.com/introduction/flow/index.html), So All Code Changes Happen Through Pull Requests
Pull requests are the best way to propose changes to the codebase (we use [Github Flow](https://guides.github.com/introduction/flow/index.html)). We actively welcome your pull requests:

1. Fork the repo and create your branch from `master`.
2. If you've added code that should be tested, add tests.
3. If you've changed APIs, update the documentation.
4. Ensure the test suite passes.
5. Make sure your code lints.
6. Issue that pull request!

## Upgrade notes
If administrators have to do something before or after an update, such as changing the configuration, say so in the commit message with a line that starts with `upgrade:`:

```
feat: sign sessions with a key of their own

Text about the change.

upgrade: Set `session.key` in config.yaml before you start this version.

Co-Authored-By: ...
```

- The line shows under **Upgrade Notes** at the top of the changelog entry and the GitHub release.
- Write each note on one line, however long, after the text and before other footers. Use several `upgrade:` lines for several notes. The check **Upgrade notes** fails if Release Please would lose one, and its summary shows the notes of the pull request.
- To add a note later, commit it alone: `git commit --allow-empty -m "upgrade: ..."`.
- If an update breaks something that worked, use the footer `BREAKING CHANGE: ...` instead. It shows above the upgrade notes, and may have a list below it.
- The description of a pull request doesn't count, only its commits. Merge with a merge commit, as squashing can lose the notes.

## Any contributions you make will be under the GNU Affero General Public Software License
In short, when you submit code changes, your submissions are understood to be under the same [AGPL 3.0 License](http://choosealicense.com/licenses/agpl-3.0) that covers the project. Feel free to contact the maintainers if that's a concern.

## Report bugs using GitHub [issues](https://github.com/PaulChristophel/agartha/issues)
We use GitHub issues to track public bugs. Report a bug by [opening a new issue](https://github.com/PaulChristophel/agartha/issues/new).

## Write bug reports with detail, background, and sample code
[This is an example](http://stackoverflow.com/q/12488905/180626) of a bug report someone wrote, and I think it's not a bad model. Here's [another example from Craig Hockenberry](http://www.openradar.me/11905408), an app developer whom I greatly respect.

**Great Bug Reports** tend to have:

- A quick summary and/or background
- Steps to reproduce
  - Be specific!
  - Give sample code if you can. [My stackoverflow question](http://stackoverflow.com/q/12488905/180626) includes sample code that *anyone* with a base R setup can run to reproduce what I was seeing
- What you expected would happen
- What actually happens
- Notes (possibly including why you think this might be happening, or stuff you tried that didn't work)

People *love* thorough bug reports. I'm not even kidding.

## License
By contributing, you agree that your contributions will be licensed under its AGPL License.

## References
This document was adapted from the open-source contribution guidelines for [Facebook's Draft](https://github.com/facebook/draft-js/blob/a9316a723f9e918afde44dea68b5f9f39b7d9b00/CONTRIBUTING.md)
