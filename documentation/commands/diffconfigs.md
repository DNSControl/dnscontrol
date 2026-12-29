# diffconfigs

`diffconfigs` compares two configuration files and reports the
differences in the same format as `preview`.

`preview` compares the records that a DNS provider currently serves with
the records in `dnsconfig.js`. `diffconfigs` compares two configuration
files instead. The old file plays the part of the provider's records, so
the output shows what would change if you replaced the old configuration
with the new one.

Credentials are not read and no provider is contacted. This makes it
useful for reviewing a refactor of `dnsconfig.js`. For example, a change
that only reorganizes the file should report `0 corrections`.

```text
Syntax:

   dnscontrol diffconfigs [command options] OLDCONFIG NEWCONFIG

   --domains value            Comma separated list of domain names to include
   --expect-no-changes        set to true for non-zero return code if there are changes
   --full                     Add headings, notifications of no changes, etc
   --dev                      Use helpers.js from disk instead of embedded copy
   --variable value, -v value Add variable that is passed to JS (applies to both files)
```

Both OLDCONFIG and NEWCONFIG are required. There are no default file
names, because `dnsconfig.js` can be either one: the old file when you
draft changes in a separate file, or the new file when you compare a
saved snapshot with your edited `dnsconfig.js`.

## File types

Each file is read according to how its name ends. The test is case
sensitive.

* `.js`: a `dnsconfig.js` file, which is run as usual.
* `.json`: the output of `dnscontrol print-ir`, read the same way as
  `preview --ir`. It is validated and normalized again after it is read.
* Any other name suffix is an error.

The two files don't have to be the same type. For example, you can save
the configuration you last pushed and later compare it with your current
`dnsconfig.js`, even after `dnsconfig.js` or the files it includes have
changed:

```shell
dnscontrol print-ir --out pushed.json
# ... edit dnsconfig.js ...
dnscontrol diffconfigs pushed.json dnsconfig.js
```

`--dev` and `--variable` only affect `.js` files. Use the same version
of `dnscontrol` to write the `.json` file and to compare it. A different
version may represent records differently, which can show up as changes
that aren't real.

{% hint style="warning" %}
`.json` files don't work with `transform` metadata (the deprecated IP
transform feature of `A()` records). Normalization applies the transform
again to addresses that were already transformed, so the results can be
wrong. Use `.js` files for configurations that use it.
{% endhint %}

## Examples

```shell
dnscontrol diffconfigs dnsconfig.js newdnsconfig.js
dnscontrol diffconfigs --expect-no-changes old.js new.js
dnscontrol diffconfigs pushed.json dnsconfig.js
```

```text
******************** Domain: example.com
3 corrections (diffconfigs)
#1: DNS PROVIDER ADDED: other (nameservers: 2)
#2: ± MODIFY www.example.com A (1.2.3.4 ttl=300) -> (9.9.9.9 ttl=600)
#3: + CREATE blog.example.com CNAME www.example.com. ttl=300
******************** Domain: brandnew.com
1 correction (diffconfigs)
#1: + CREATE brandnew.com A 7.7.7.7 ttl=300
Domains in dnsconfig.js that are omitted from newdnsconfig.js (no longer managed; they are not deleted):
    gone.com
Domains in newdnsconfig.js that are not in dnsconfig.js (newly created):
    brandnew.com
Done. 4 corrections.
WARNING: This process does not access the API of any providers. If changes were made outside of dnscontrol they will be invisible. Use `preview --config newdnsconfig.js` to see those changes.
```

If the new file is a `.json` file, the warning suggests
`preview --ir FILE` instead of `preview --config FILE`.

## What is compared

* The DNS records of each domain, including the effect of `IGNORE()`,
  `NO_PURGE` and similar features of the new configuration.
* Each domain's registrar, DNS providers (and their nameserver counts),
  `NAMESERVER()`s and `AUTODNSSEC` setting.
* Domains that were added or removed. A domain that is only in the new
  file is diffed against no records, so all of its records are reported
  as created. A domain that is only in the old file is not diffed, since
  removing a domain from `dnsconfig.js` does not delete it.

At the end of the run, after the per-domain output, two lists are
printed: the domains that the new file omits (they are no longer
managed), and the domains that are new in the new file (they are newly
created). `--expect-no-changes` fails if either list is not empty.

## Limitations

Some differences can only be seen by contacting a provider, so
`diffconfigs` does not report them:

* NS records that `preview` adds for the nameservers a provider assigns.
* Provider-specific adjustments, such as a provider that rounds TTLs.
* Provider-specific validation, unless the provider's type is given in
  `NewDnsProvider()` (the type is not read from `creds.json`).
