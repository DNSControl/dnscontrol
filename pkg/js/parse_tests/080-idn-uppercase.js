// Uppercase (and fullwidth) Unicode is mapped before punycode conversion,
// so these are the same names as their lowercase forms.
D("ДОМЕН.РФ", REGISTRAR(), SERVICE("bind"),
    A("@", "192.0.2.1"),
    A("Ф", "192.0.2.2"),
    CNAME("www", "Ф.ДОМЕН.РФ."),
    MX("@", 10, "ＭＡＩＬ.example.com."),
);

// D_EXTEND() subdomains are mapped the same way. D_EXTEND() finds the D()
// without regard to case, so the lowercase and mixed-case spellings extend
// the same zone.
D_EXTEND("Ж.домен.рф",
    A("Ц", "192.0.2.3"),
);
D_EXTEND("ж.Домен.Рф",
    A("Ч", "192.0.2.4"),
);
