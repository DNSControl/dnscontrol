D("foo.com!external", REGISTRAR("Third-Party"), SERVICE("Cloudflare"),
    A("@", "1.2.3.4"),
);

D("foo.com!internal", REGISTRAR("Third-Party"), SERVICE("Cloudflare"),
    INCLUDE("foo.com!external"),
    A("local", "127.0.0.1"),
);
