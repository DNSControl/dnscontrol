// Zone and subdomain Zone:
D("foo.com", REGISTRAR("Third-Party"),
    A("@", "10.1.1.1"),
    A("www", "10.2.2.2"),
);
D("bar.foo.com", REGISTRAR("Third-Party"),
    A("@", "10.3.3.3"),
    A("www", "10.4.4.4"),
);

// Zone that gets extended
D("foo.edu", REGISTRAR("Third-Party"),
    A("@", "10.5.5.5"),
    A("www", "10.6.6.6"),
);
D_EXTEND("foo.edu",
    A("more1", "10.7.7.7"),
    A("more2", "10.8.8.8"),
);
