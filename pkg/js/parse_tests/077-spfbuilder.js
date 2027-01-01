var REG = NewRegistrar("none");
var DSP = NewDnsProvider("bind");

// Only the required option.
D("minimal.com", REG, DnsProvider(DSP),
    SPF_BUILDER({
        parts: ["v=spf1", "ip4:192.0.2.0/24", "-all"],
    }),
);

// Label, string TTL and flatten (which adds the default raw record). The
// parts have no include:, so flattening needs no DNS lookups.
D("flatten.com", REG, DnsProvider(DSP),
    SPF_BUILDER({
        label: "mail",
        ttl: "1h",
        parts: ["v=spf1", "ip4:192.0.2.0/24", "ip4:198.51.100.0/24", "~all"],
        flatten: ["spf.example.net", "spf2.example.net"],
        keepIgnoredRedirects: true,
    }),
);

// raw: "" disables the raw record; a numeric TTL.
D("noraw.com", REG, DnsProvider(DSP),
    SPF_BUILDER({
        raw: "",
        ttl: 600,
        parts: ["v=spf1", "ip4:192.0.2.0/24", "-all"],
        flatten: ["spf.example.net"],
    }),
);

// A custom raw label.
D("customraw.com", REG, DnsProvider(DSP),
    SPF_BUILDER({
        raw: "_myraw",
        parts: ["v=spf1", "ip4:192.0.2.0/24", "-all"],
        flatten: ["spf.example.net"],
    }),
);

// Splitting, with string sizes.
D("split.com", REG, DnsProvider(DSP),
    SPF_BUILDER({
        overflow: "_spf%d",
        overhead1: "5",
        txtMaxSize: "60",
        parts: ["v=spf1", "ip4:192.0.2.0/24", "ip4:198.51.100.0/24", "ip4:203.0.113.0/24", "-all"],
    }),
);

// Define once, use many; and under D_EXTEND().
var SPF_SHARED = SPF_BUILDER({
    parts: ["v=spf1", "ip4:203.0.113.0/24", "-all"],
});
D("shared1.com", REG, DnsProvider(DSP), SPF_SHARED);
D("shared2.com", REG, DnsProvider(DSP), DefaultTTL(900), SPF_SHARED);
D_EXTEND("sub.shared1.com", SPF_SHARED);

// Splitting, with numeric sizes. Before SPF_BUILDER was a Go builder, numbers
// were corrupted on the way to the metadata and ignored.
D("splitnum.com", REG, DnsProvider(DSP),
    SPF_BUILDER({
        overflow: "_spf%d",
        overhead1: 5,
        txtMaxSize: 60,
        parts: ["v=spf1", "ip4:192.0.2.0/24", "ip4:198.51.100.0/24", "ip4:203.0.113.0/24", "-all"],
    }),
);

// null options are treated as not set, as they were in JavaScript.
D("nulls.com", REG, DnsProvider(DSP),
    SPF_BUILDER({
        label: null,
        raw: null,
        ttl: null,
        parts: ["v=spf1", "ip4:192.0.2.0/24", "-all"],
        flatten: ["spf.example.net"],
    }),
);
