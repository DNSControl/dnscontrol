D("example.com", REGISTRAR("Third-Party"), SERVICE("otherconfig"),
    A("main", "3.3.3.3"),
);

D("example.com!inside", REGISTRAR("Third-Party"), SERVICE("Cloudflare"),
    A("main", "1.1.1.1"),
);

D("example.com!outside", REGISTRAR("Third-Party"), SERVICE("bind"),
    A("main", "8.8.8.8"),
);

D_EXTEND("example.com",
    A("www", "33.33.33.33"),
);

D_EXTEND("example.com!inside",
    A("main", "11.11.11.11"),
);

D("example.net", REGISTRAR("Third-Party"), SERVICE("bind"),
    A("www", "203.0.113.1"),
);

D_EXTEND("example.net!",
    A("main", "203.0.113.12"),
);

D("example.net!inside", REGISTRAR("Third-Party"), SERVICE("Cloudflare"),
    INCLUDE("example.net!"),
    A("main", "192.0.2.1"),
);

D("example.net!outside", REGISTRAR("Third-Party"), SERVICE("bind"),
    INCLUDE("example.net"),
    A("main", "203.0.113.1"),
);

D("empty.example.net", REGISTRAR("Third-Party"), SERVICE("bind"),
    A("www", "203.0.113.2"),
);

D_EXTEND("empty.example.net!",
    A("main", "203.0.113.22"),
);

D("example-b.net!", REGISTRAR("Third-Party"), SERVICE("bind"),
    A("www", "203.0.113.1"),
);

D_EXTEND("example-b.net",
    A("main", "203.0.113.12"),
);

D_EXTEND("sub.example-b.net",
    A("main", "203.0.113.12"),
);

D_EXTEND("sub.empty.example.net!",
    A("main", "203.0.113.22"),
);
