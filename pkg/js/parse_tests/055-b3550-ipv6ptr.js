D(REV("2011:abcd::/32"), REGISTRAR(), SERVICE("bind"),
    PTR("2011:abcd::11", "host11.example.com."),
    PTR(REV("2011:abcd::22"), "host22.example.com."),
);

D(REV("2001:db8::/32"), REGISTRAR(), SERVICE("bind"),
    PTR("2001:db8::11", "server11.example.com."),
    PTR(REV("2001:db8::22"), "server22.example.com."),
);

D_EXTEND("d.c.b.a.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.8.b.d.0.1.0.0.2.ip6.arpa",
    PTR("2001:db8::abcd", "abcd.example.com."),
    PTR("2001:db8::abce", "abce.example.com.")
);
