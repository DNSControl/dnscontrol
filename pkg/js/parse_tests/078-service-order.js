// dnsProviderOrder keeps the order of the SERVICE() calls.
D("example.com", REGISTRAR(), SERVICE("zulu"), SERVICE("alpha"), SERVICE("mike"),
    A("@", "192.0.2.1"),
);

D("example.org", REGISTRAR(), SERVICE("alpha"), SERVICE("zulu"),
    A("@", "192.0.2.2"),
);

// D_EXTEND() adds SERVICE()s after those of the D().
D_EXTEND("example.org", SERVICE("mike"));

// DEFAULTS() SERVICE()s come before those of the D().
DEFAULTS(SERVICE("zulu"));
D("example.net", REGISTRAR(), SERVICE("alpha"),
    A("@", "192.0.2.3"),
);
