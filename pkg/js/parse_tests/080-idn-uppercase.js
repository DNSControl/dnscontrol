// Uppercase (and fullwidth) Unicode is mapped before punycode conversion,
// so these are the same names as their lowercase forms.
D("ДОМЕН.РФ", REGISTRAR(), SERVICE("bind"),
    A("@", "192.0.2.1"),
    A("Ф", "192.0.2.2"),
    CNAME("www", "Ф.ДОМЕН.РФ."),
    MX("@", 10, "ＭＡＩＬ.example.com."),
);

// D_EXTEND() subdomains are mapped the same way. (D_EXTEND() finds the
// D() by comparing the names as typed, so it uses the same spelling.)
D_EXTEND("Ж.ДОМЕН.РФ",
    A("Ц", "192.0.2.3"),
);
