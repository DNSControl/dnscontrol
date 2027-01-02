# newpreview/newpush output

{% hint style="warning" %}
**EXPERIMENTAL**: `newpreview` and `newpush` are experimental and will
replace `preview` and `push`. Their output may change in incompatible ways.
{% endhint %}

`newpreview` and `newpush` print one of four levels of detail:

* `--brief`: only what changes. Headings and counts are printed only if they are non-zero.
* the default, if no flag is given.
* `--full`: every heading and count, even if zero, plus basic operations and statistics.
* `--debug` (a [global flag](globalflags.md): `dnscontrol --debug newpreview`): everything. It overrides `--brief` and `--full`. Each line starts with the name of the item (in the table below) that printed it, such as `[numcorr]`. Warnings, errors and informational messages are labelled `[warning]`, `[error]` and `[report]`. Output that is not one of these items, including provider debug messages, has no label.

`--brief` and `--full` can not be used together. Everything is printed to standard output. Errors and warnings are always printed.

`--reportmax N` limits the report of ignored and `NO_PURGE`'d records to `N` records per zone (default 5). `--full` and `--debug` report them all.

This table lists what each level prints. "if" means only if it is non-zero (or, for a heading, only if it has corrections); "always" means even if it is zero.

<!-- output-presets-start -->
| Item | Description | `--brief` | default | `--full` | `--debug` |
|---|---|---|---|---|---|
| `phase` | Phase title | on | on | on | on |
| `plan` | The plan: what will be gathered and changed |  |  | on | on |
| `wait` | Awaiting concurrent items |  |  |  | on |
| `headzone` | Zone heading (If: only if the zone has corrections) | if | always | always | always |
| `providerhead` | DNS provider heading (If: only if it has corrections) | if | if | always | always |
| `registrarhead` | Registrar heading (If: only if it has corrections) | if | if | always | always |
| `numcorr` | Number of corrections (If: only if non-zero) | if | if | always | always |
| `diffs` | Individual record changes | on | on | on | on |
| `totalcor` | Total corrections |  | on | on | on |
| `ignored` | Ignored/NO_PURGE'd records (If: at most --reportmax per zone) |  | if | always | always |
| `filecreationneeded` | Warning that a file/directory does not exist |  |  |  | on |
| `filecreation` | News that a file/directory is being created | on | on | on | on |
| `basicops` | Basic operations, such as "Reading dnsconfig.js" |  |  | on | on |
| `debugops` | Detailed operations |  |  |  | on |
| `inaccuratestats` | The "Inaccurate statistics" line |  |  | on | on |
| `completed` | The "completed with N errors" line (If: only if there are errors) | if | if | always | always |
<!-- output-presets-end -->
