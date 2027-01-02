// D_EXTEND() and INCLUDE() find the D() without regard to the case of
// the domain name.
D("Example.COM", REGISTRAR(), SERVICE("bind"),
    A("@", "192.0.2.1"),
);
D_EXTEND("EXAMPLE.com",
    A("one", "192.0.2.2"),
);
D_EXTEND("Sub.Example.Com",
    A("two", "192.0.2.3"),
);

// The tag is not part of the name: its case still has to match.
D("example.net!Inside", REGISTRAR(), SERVICE("bind"));
D_EXTEND("WWW.Example.NET!Inside",
    A("@", "192.0.2.4"),
);

D("example.org", REGISTRAR(), SERVICE("bind"),
    INCLUDE("EXAMPLE.COM"),
);
