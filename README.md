# DNSControl

[![DNSControl/dnscontrol/build](https://github.com/DNSControl/dnscontrol/actions/workflows/pr_build.yml/badge.svg)](https://github.com/DNSControl/dnscontrol/actions/workflows/pr_build.yml)
[![OpenSSF Scorecard](https://api.scorecard.dev/projects/github.com/DNSControl/dnscontrol/badge)](https://scorecard.dev/viewer/?uri=github.com/DNSControl/dnscontrol)
[![Google Group](https://img.shields.io/badge/google%20group-chat-green.svg)](https://groups.google.com/forum/#!forum/dnscontrol-discuss)
[![PkgGoDev](https://pkg.go.dev/badge/github.com/DNSControl/dnscontrol)](https://pkg.go.dev/github.com/DNSControl/dnscontrol/v5)

[DNSControl](https://docs.dnscontrol.org/) is Infrastructure as Code for DNS.
It includes a full-featured configuration language (Javascript-compatible),
plus "plug-ins" that speak to DNS provider APIs such as AWS Route 53,
Cloudflare, and Gandi. It can send the same DNS records to multiple providers.
It runs anywhere Go runs (Linux, macOS, Windows). The provider model is
extensible, so more providers can be added.

## An Example

`dnsconfig.js`:

```js
D("example.com", REGISTRAR("ndc_main"), SERVICE("r53_main"),
  A("@", "1.2.3.4"),
  CNAME("www","@"),
  MX("@",5,"mail.myserver.com."),
  A("test", "5.6.7.8")
)
```

Running `dnscontrol preview` will talk to the providers (here name.com as registrar and route 53 as the dns host), and determine what changes need to be made.

Running `dnscontrol push` will make those changes with the provider and my dns records will be correctly updated.

The easiest way to run DNSControl is to use the Docker container:

```shell
docker run --rm -it -v "$(pwd):/dns"  ghcr.io/dnscontrol/dnscontrol preview
```

## Getting Started

The quickest way to start is [`dnscontrol init`](https://docs.dnscontrol.org/commands/init). The interactive wizard asks for your DNS provider and registrar, verifies your credentials and writes a working `creds.json` and `dnsconfig.js`, including the records that already exist in your zones.

See the [Getting Started](https://docs.dnscontrol.org/getting-started/getting-started) page on the documentation site for the full walkthrough.

Want full "GitOps" control of your DNS data? Clone the [dns-config](https://github.com/DNSControl/dns-config) starter repo to get started!

## Supported Providers

<!-- provider-table-start -->

DNSControl supports 82 DNS providers and registrars:

| | | | | |
| ----- | ----- | ----- | ----- | ----- |
| [AdGuard Home](https://docs.dnscontrol.org/provider/adguardhome) | [Akamai Edge DNS](https://docs.dnscontrol.org/provider/akamaiedgedns) | [Alibaba Cloud DNS](https://docs.dnscontrol.org/provider/alidns) | [Amazon Route 53](https://docs.dnscontrol.org/provider/route53)¹ | [AutoDNS](https://docs.dnscontrol.org/provider/autodns)¹ |
| [AXFR + DDNS](https://docs.dnscontrol.org/provider/axfrddns) | [Azure DNS](https://docs.dnscontrol.org/provider/azuredns) | [Azure Private DNS](https://docs.dnscontrol.org/provider/azureprivatedns) | [Bunny DNS](https://docs.dnscontrol.org/provider/bunnydns) | [CentralNic Reseller](https://docs.dnscontrol.org/provider/cnr)¹ |
| [Cloudflare](https://docs.dnscontrol.org/provider/cloudflareapi) | [ClouDNS](https://docs.dnscontrol.org/provider/cloudns)¹ | [CloudPress](https://docs.dnscontrol.org/provider/cloudpress) | [Constellix](https://docs.dnscontrol.org/provider/constellix) | [CSC Global](https://docs.dnscontrol.org/provider/cscglobal)¹ |
| [deSEC](https://docs.dnscontrol.org/provider/desec) | [DigitalOcean](https://docs.dnscontrol.org/provider/digitalocean) | [DNS Kitchen](https://docs.dnscontrol.org/provider/dnskitchen) | [DNS Made Easy](https://docs.dnscontrol.org/provider/dnsmadeeasy) | [DNS over HTTPS](https://docs.dnscontrol.org/provider/dnsoverhttps)² |
| [dnscale](https://docs.dnscontrol.org/provider/dnscale) | [DNSimple](https://docs.dnscontrol.org/provider/dnsimple)¹ | [Domainnameshop](https://docs.dnscontrol.org/provider/domainnameshop) | [Dynadot](https://docs.dnscontrol.org/provider/dynadot)² | [Dynu](https://docs.dnscontrol.org/provider/dynu) |
| [easyname](https://docs.dnscontrol.org/provider/easyname)² | [Exoscale](https://docs.dnscontrol.org/provider/exoscale) | [FortiGate](https://docs.dnscontrol.org/provider/fortigate) | [G-Core Labs](https://docs.dnscontrol.org/provider/gcore) | [Gandi v5](https://docs.dnscontrol.org/provider/gandiv5)¹ |
| [Gidinet](https://docs.dnscontrol.org/provider/gidinet)¹ | [Gigahost](https://docs.dnscontrol.org/provider/gigahost) | [Google Cloud DNS](https://docs.dnscontrol.org/provider/gcloud) | [Hetzner DNS](https://docs.dnscontrol.org/provider/hetznerv2) | [hosting.de](https://docs.dnscontrol.org/provider/hostingde)¹ |
| [Huawei Cloud DNS](https://docs.dnscontrol.org/provider/huaweicloud) | [Hurricane Electric DNS](https://docs.dnscontrol.org/provider/hedns) | [Infoblox](https://docs.dnscontrol.org/provider/infoblox) | [Infomaniak](https://docs.dnscontrol.org/provider/infomaniak) | [Internet.bs](https://docs.dnscontrol.org/provider/internetbs)² |
| [INWX](https://docs.dnscontrol.org/provider/inwx)¹ | [IONOS](https://docs.dnscontrol.org/provider/ionos) | [ISC BIND](https://docs.dnscontrol.org/provider/bind) | [Joker.com](https://docs.dnscontrol.org/provider/joker) | [Linode](https://docs.dnscontrol.org/provider/linode) |
| [Loopia](https://docs.dnscontrol.org/provider/loopia)¹ | [LuaDNS](https://docs.dnscontrol.org/provider/luadns) | [MikroTik RouterOS](https://docs.dnscontrol.org/provider/mikrotik) | [Misaka.io](https://docs.dnscontrol.org/provider/misaka) | [mittwald mStudio](https://docs.dnscontrol.org/provider/mittwald) |
| [Mythic Beasts](https://docs.dnscontrol.org/provider/mythicbeasts) | [Name.com](https://docs.dnscontrol.org/provider/namedotcom)¹ | [Namecheap](https://docs.dnscontrol.org/provider/namecheap)¹ | [NameOcean](https://docs.dnscontrol.org/provider/nameocean) | [Netbird](https://docs.dnscontrol.org/provider/netbird) |
| [netcup](https://docs.dnscontrol.org/provider/netcup) | [Netlify](https://docs.dnscontrol.org/provider/netlify) | [Netnod](https://docs.dnscontrol.org/provider/netnod) | [NexDNS](https://docs.dnscontrol.org/provider/nexdns) | [NS1](https://docs.dnscontrol.org/provider/ns1) |
| [Openprovider](https://docs.dnscontrol.org/provider/openprovider) | [OpenSRS](https://docs.dnscontrol.org/provider/opensrs)² | [OpenWrt](https://docs.dnscontrol.org/provider/openwrt) | [Oracle Cloud Infrastructure](https://docs.dnscontrol.org/provider/oracle) | [OVHcloud](https://docs.dnscontrol.org/provider/ovh)¹ |
<<<<<<< HEAD
| [Packetframe](https://docs.dnscontrol.org/provider/packetframe) | [Porkbun](https://docs.dnscontrol.org/provider/porkbun)¹ | [PowerDNS](https://docs.dnscontrol.org/provider/powerdns) | [PrimeDNS](https://docs.dnscontrol.org/provider/primedns) | [questeldomains.com](https://docs.dnscontrol.org/provider/questeldomains) |
| [Realtime Register](https://docs.dnscontrol.org/provider/realtimeregister)¹ | [RWTH Aachen](https://docs.dnscontrol.org/provider/rwth) | [Sakura Cloud](https://docs.dnscontrol.org/provider/sakuracloud) | [Scaleway](https://docs.dnscontrol.org/provider/scaleway) | [SoftLayer](https://docs.dnscontrol.org/provider/softlayer) |
| [Spaceship](https://docs.dnscontrol.org/provider/spaceship)¹ | [Tencent Cloud DNS](https://docs.dnscontrol.org/provider/tencentdns)¹ | [TransIP](https://docs.dnscontrol.org/provider/transip) | [UniFi](https://docs.dnscontrol.org/provider/unifi) | [Vercel](https://docs.dnscontrol.org/provider/vercel) |
| [Vultr](https://docs.dnscontrol.org/provider/vultr) | [WebSupport](https://docs.dnscontrol.org/provider/websupport) |  |  |  |
=======
| [Packetframe](https://docs.dnscontrol.org/provider/packetframe) | [Porkbun](https://docs.dnscontrol.org/provider/porkbun)¹ | [PowerDNS](https://docs.dnscontrol.org/provider/powerdns) | [PrimeDNS](https://docs.dnscontrol.org/provider/primedns) | [Realtime Register](https://docs.dnscontrol.org/provider/realtimeregister)¹ |
| [deSEC](https://docs.dnscontrol.org/provider/desec) | [DigitalOcean](https://docs.dnscontrol.org/provider/digitalocean) | [DNS Made Easy](https://docs.dnscontrol.org/provider/dnsmadeeasy) | [DNS over HTTPS](https://docs.dnscontrol.org/provider/dnsoverhttps)² | [dnscale](https://docs.dnscontrol.org/provider/dnscale) |
| [DNSimple](https://docs.dnscontrol.org/provider/dnsimple)¹ | [Domainnameshop](https://docs.dnscontrol.org/provider/domainnameshop) | [Dynadot](https://docs.dnscontrol.org/provider/dynadot)² | [Dynu](https://docs.dnscontrol.org/provider/dynu) | [easyname](https://docs.dnscontrol.org/provider/easyname)² |
| [Exoscale](https://docs.dnscontrol.org/provider/exoscale) | [FortiGate](https://docs.dnscontrol.org/provider/fortigate) | [G-Core Labs](https://docs.dnscontrol.org/provider/gcore) | [Gandi v5](https://docs.dnscontrol.org/provider/gandiv5)¹ | [Gidinet](https://docs.dnscontrol.org/provider/gidinet)¹ |
| [Gigahost](https://docs.dnscontrol.org/provider/gigahost) | [Google Cloud DNS](https://docs.dnscontrol.org/provider/gcloud) | [Hetzner DNS](https://docs.dnscontrol.org/provider/hetznerv2) | [hosting.de](https://docs.dnscontrol.org/provider/hostingde)¹ | [Huawei Cloud DNS](https://docs.dnscontrol.org/provider/huaweicloud) |
| [Hurricane Electric DNS](https://docs.dnscontrol.org/provider/hedns) | [Infoblox](https://docs.dnscontrol.org/provider/infoblox) | [Infomaniak](https://docs.dnscontrol.org/provider/infomaniak) | [Internet.bs](https://docs.dnscontrol.org/provider/internetbs)² | [INWX](https://docs.dnscontrol.org/provider/inwx)¹ |
| [IONOS](https://docs.dnscontrol.org/provider/ionos) | [ISC BIND](https://docs.dnscontrol.org/provider/bind) | [Joker.com](https://docs.dnscontrol.org/provider/joker) | [Linode](https://docs.dnscontrol.org/provider/linode) | [Loopia](https://docs.dnscontrol.org/provider/loopia)¹ |
| [LuaDNS](https://docs.dnscontrol.org/provider/luadns) | [MikroTik RouterOS](https://docs.dnscontrol.org/provider/mikrotik) | [Misaka.io](https://docs.dnscontrol.org/provider/misaka) | [mittwald mStudio](https://docs.dnscontrol.org/provider/mittwald) | [Mythic Beasts](https://docs.dnscontrol.org/provider/mythicbeasts) |
| [Name.com](https://docs.dnscontrol.org/provider/namedotcom)¹ | [Namecheap](https://docs.dnscontrol.org/provider/namecheap)¹ | [NameOcean](https://docs.dnscontrol.org/provider/nameocean) | [Netbird](https://docs.dnscontrol.org/provider/netbird) | [netcup](https://docs.dnscontrol.org/provider/netcup) |
| [Netlify](https://docs.dnscontrol.org/provider/netlify) | [Netnod](https://docs.dnscontrol.org/provider/netnod) | [NexDNS](https://docs.dnscontrol.org/provider/nexdns) | [NS1](https://docs.dnscontrol.org/provider/ns1) | [Openprovider](https://docs.dnscontrol.org/provider/openprovider) |
| [OpenSRS](https://docs.dnscontrol.org/provider/opensrs)² | [OpenWrt](https://docs.dnscontrol.org/provider/openwrt) | [Oracle Cloud Infrastructure](https://docs.dnscontrol.org/provider/oracle) | [OVHcloud](https://docs.dnscontrol.org/provider/ovh)¹ | [Packetframe](https://docs.dnscontrol.org/provider/packetframe) |
| [Porkbun](https://docs.dnscontrol.org/provider/porkbun)¹ | [PowerDNS](https://docs.dnscontrol.org/provider/powerdns) | [PrimeDNS](https://docs.dnscontrol.org/provider/primedns) | [questeldomains.com](https://docs.dnscontrol.org/provider/questeldomains) | [Realtime Register](https://docs.dnscontrol.org/provider/realtimeregister)¹ |
| [RWTH Aachen](https://docs.dnscontrol.org/provider/rwth) | [Sakura Cloud](https://docs.dnscontrol.org/provider/sakuracloud) | [Scaleway](https://docs.dnscontrol.org/provider/scaleway) | [SoftLayer](https://docs.dnscontrol.org/provider/softlayer) | [Spaceship](https://docs.dnscontrol.org/provider/spaceship)¹ |
| [Tencent Cloud DNS](https://docs.dnscontrol.org/provider/tencentdns)¹ | [TransIP](https://docs.dnscontrol.org/provider/transip) | [UniFi](https://docs.dnscontrol.org/provider/unifi) | [Vercel](https://docs.dnscontrol.org/provider/vercel) | [Vultr](https://docs.dnscontrol.org/provider/vultr) |
| [WebSupport](https://docs.dnscontrol.org/provider/websupport) |  |  |  |  |
>>>>>>> origin/feat/dnskitchen

¹also supports registrar functions
²registrar only

<!-- provider-table-end -->

## Benefits

- **Less error-prone** than editing a BIND zone file.
- **More reproducible**  than clicking buttons on a web portal.
- **Easily switch between DNS providers:**  The DNSControl language is
  vendor-agnostic.  If you use it to maintain your DNS zone records,
  you can switch between DNS providers easily. In fact, DNSControl
  will upload your DNS records to multiple providers, which means you
  can test one while switching to another. We've switched providers 3
  times in three years and we've never lost a DNS record.
- **Apply CI/CD principles to DNS!**  StackOverflow maintains their
  DNSControl configurations in Git and use our CI system to roll out
  changes.  Keeping DNS information in a VCS means we have full
  history.  Using CI enables us to include unit-tests and
  system-tests.  Remember when you forgot to include a "." at the end
  of an MX record?  We haven't had that problem since we included a
  test to make sure Tom doesn't make that mistake... again.
- **Adopt (GitOps) PR-based updates.**  Allow developers to send updates as PRs,
  which you can review before you approve.
- **Variables save time!**  Assign an IP address to a constant and use the
  variable name throughout the file. Need to change the IP address
  globally? Just change the variable and "recompile."
- **Macros!**  Define your SPF records, MX records, or other repeated data
  once and re-use them for all domains.
- **Control Cloudflare from a single source of truth.**  Enable/disable
  Cloudflare proxying (the "orange cloud" button) directly from your
  DNSControl files.
- **Keep similar domains in sync** with transforms and other features.  If
  one domain is supposed to be a filtered version of another, this is
  easy to set up.
- **It is extendable!**  All the DNS providers are written as plugins.
  Writing new plugins is very easy.

## Installation

DNSControl can be installed via packages for macOS, Linux and Windows, or from source code. See the [official instructions](https://docs.dnscontrol.org/getting-started/getting-started#id-1.-install-the-software).

## Via GitHub Actions (GHA)

The official GitHub Action is: [github.com/dnscontrol/dnscontrol-action](https://github.com/dnscontrol/dnscontrol-action)

Others have been created such as:

* [github.com/metabrainz/dnscontrol-action](https://github.com/metabrainz/dnscontrol-action)
* [github.com/gacts/install-dnscontrol](https://github.com/gacts/install-dnscontrol)

## Deprecation warnings (updated 2026-08-17)

- **REV() will switch from RFC2317 to RFC4183 sometime after v5.0 is released.** This is a breaking change. Warnings are output if your configuration is affected. See https://docs.dnscontrol.org/language-reference/top-level-functions/revcompat
- **NAMEDOTCOM, OPENSRS, and SOFTLAYER need maintainers!** These providers have no maintainer. Maintainers respond to PRs and fix bugs in a timely manner, and try to stay on top of protocol changes. Interested in being a hero and adopting them?  Contact tal at what exit dot org.

## Contributing

Want to contribute? Whether it's fixing a bug, adding a new DNS provider, or improving documentation, contributions are welcome. See [CONTRIBUTING.md](CONTRIBUTING.md) for how to get started.

## More info at our website

The website: [https://docs.dnscontrol.org/](https://docs.dnscontrol.org/)

The getting started guide: [https://docs.dnscontrol.org/getting-started/getting-started](https://docs.dnscontrol.org/getting-started/getting-started)

## Stargazers over time

[![Stargazers over time](https://starchart.cc/DNSControl/dnscontrol.svg?variant=adaptive)](https://starchart.cc/DNSControl/dnscontrol)
