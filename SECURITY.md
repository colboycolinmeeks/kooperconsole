# Security policy

## Supported versions

Security fixes are made for the latest release. Please upgrade to it before
reporting a problem.

| Version | Supported |
|---|---|
| 1.2.x (latest) | Yes |
| 1.1.x | No |
| 1.0.x | No |
| Development builds before 1.0.0 | No |

## Reporting a vulnerability

Please **do not report security problems in public issues**. Instead, report
them privately, either way:

- with GitHub's **[Report a vulnerability](https://github.com/colboycolinmeeks/kooperconsole/security/advisories/new)**
  form (the repository's **Security** tab), or
- by email to [support@colinmeeks.com](mailto:support@colinmeeks.com), with
  "Kooper Console security" in the subject.

Please include:

- the version (`kc --version`), terminal, shell and operating system;
- the options and config file settings kc was started with;
- what the problem is and what an attacker could do with it;
- steps, or a file whose contents (`cat` it in kc) reproduce it.

Kooper Console is maintained by one person in their own time, so there is
no guaranteed response time. You should hear back within a week. Once the
problem is confirmed, a fix will be released as soon as practical, and you
will be credited in the release notes unless you would rather not be.

## What counts as a vulnerability

kc runs your shell and the programs you start in it, as you. The thing it
must protect is the line between **output** (anything a program prints, or
a file you `cat`) and **you**. Examples of things to report privately:

- output that makes kc run a command, type into a shell, change a tab,
  change directory or act in any other way, for example by forging kc's own
  escape sequences without the tab's nonce;
- output that reads the clipboard, or reads anything back from kc or the
  terminal it runs in, beyond the standard replies a terminal gives;
- output that reaches the host terminal as an escape sequence through a
  title, notification, folder name or anything else kc shows or passes on;
- a paste that runs a command on its own (escaping bracketed paste);
- output that hangs or crashes kc, or makes it use memory or start
  programs without limit (denial of service);
- kc's history, session or tab folders being readable by other users;
- release downloads that don't match `SHA256SUMS`.

### By design

These are documented in the README and are not vulnerabilities:

- **Programs run as you.** Anything you run in kc can do what you can do.
- **Programs can set the clipboard** (OSC 52), as in most terminals.
- **Notifications** from programs (OSC 9 and 777) are passed to your
  terminal, or shown on your desktop, cleaned of escape sequences and at
  most five in ten seconds from each tab.
- **Prompt marks** (OSC 133) can be printed by any program, so it can put
  false `✓`/`✗` marks and prompts in its own output, or change what "copy
  last output" takes. They do nothing else.
- **`kc status`** can be run by anything in a tab, to set that tab's icon.
- **Actions** (`~/.config/kc/actions`) and a project's **`.kc` file** are
  commands typed into the shell when you choose them. A `.kc` file comes
  with the project, so read one before running its commands, as you would
  a Makefile. An action's `$1`, `$2`… values are put in as you type them,
  without quoting.
- **The history** records the commands you run (except those starting with
  a space) in a file only you can read.
