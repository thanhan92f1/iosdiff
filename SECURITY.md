# Security policy

## Supported versions

Only the latest released minor version receives security fixes.

## Reporting a vulnerability

Please **do not** open a public issue for security problems.

Report vulnerabilities privately through GitHub:
**Security → Report a vulnerability** on
<https://github.com/thanhan92f1/iosdiff/security/advisories/new>.

Useful details: affected version, configuration (with secrets removed), and
steps to reproduce. You should receive an initial answer within a week.

## Scope notes

iosdiff only reads files and writes to standard output. Reports about
crashes or excessive resource use on crafted input (the parser is fuzzed in
CI), or remediation output that could be misread in a dangerous way, are
welcome.
