// Provider metadata keys are written in sorted order, whatever order the
// config uses. (otto, the engine before sobek, always sorted them.)
var REG = NewRegistrar("reg", "NONE", {
    zebra: "z",
    apple: "a",
});
var DNS = NewDnsProvider("dns", "BIND", {
    default_soa: {
        master: "ns1.example.com.",
        mbox: "hostmaster.example.com.",
        refresh: 3600,
        retry: 600,
        expire: 604800,
        minttl: 1440,
    },
    default_ns: ["ns2.example.com.", "ns1.example.com."],
});
var DNS2 = NewDnsProvider("dns2", "BIND");

D("example.com", REG, DnsProvider(DNS),
    A("@", "192.0.2.1"),
);
D("example.org", REG, SERVICE("dns2", 2, {
        settings: { url: "https://example.com/?a=1&b=2", count: 2026112901, ratio: 1.50 },
        another: "value",
    }),
    A("@", "192.0.2.2"),
);
