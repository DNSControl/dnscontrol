// Test ACME_PERSIST_BUILDER (ACME dns-persist-01): the required options,
// wildcard, persistUntil as a number, a date string and a Date, two CAs at one
// name, a label, TTL() at the call, and D_EXTEND().

D("domain.tld", "none",
    ACME_PERSIST_BUILDER("@", {
        issuer: "ca1.example",
        accountdigest: "sha-256/qGV7z_u4K-mcpnqe1n9rforNnuQWLcNZTidyrtOhWac",
        wildcard: true,
    }, TTL("1h")),
    ACME_PERSIST_BUILDER("@", {
        issuer: "ca2.example",
        accountdigest: "sha-256/FoiSuymBL2Pk3iIpv5oPODm9wrZGRzLXBohP1QHVc2Y",
        persistUntil: 1924992000,
    }, TTL("1h")),
    ACME_PERSIST_BUILDER("www", {
        issuer: "authority.example",
        accountdigest: "sha-256/5SQm7n6tPh2-PlLbCKGnViTXX5z19SCN4cPGQHSk-kw",
        wildcard: true,
        persistUntil: "2031-01-01T00:00:00Z",
    }),
    ACME_PERSIST_BUILDER("date", {
        issuer: "authority.example",
        accountdigest: "sha-256/5SQm7n6tPh2-PlLbCKGnViTXX5z19SCN4cPGQHSk-kw",
        persistUntil: new Date("2031-01-01T00:00:00Z"),
    }),
);

D_EXTEND("sub.domain.tld",
    ACME_PERSIST_BUILDER("@", {
        issuer: "authority.example",
        accountdigest: "sha-256/5SQm7n6tPh2-PlLbCKGnViTXX5z19SCN4cPGQHSk-kw",
    }),
);
