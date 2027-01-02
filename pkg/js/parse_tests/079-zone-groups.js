// SET_ZONE_GROUPS() adds groups in order. pkg/normalize removes
// duplicates, keeping the first. Names are case-sensitive.
D("example.com", REGISTRAR(), SERVICE("bind"),
    SET_ZONE_GROUPS("primary", "eu"),
    SET_ZONE_GROUPS("eu", "Primary"),
);

// A zone with no groups has no zone_groups field.
D("example.org", REGISTRAR(), SERVICE("bind"));

// D_EXTEND() adds groups after those of the D().
D("example.net", REGISTRAR(), SERVICE("bind"), SET_ZONE_GROUPS("secondary"));
D_EXTEND("example.net", SET_ZONE_GROUPS("us"));

// DEFAULTS() groups come before those of the D().
DEFAULTS(SET_ZONE_GROUPS("managed"));
D("example.info", REGISTRAR(), SERVICE("bind"), SET_ZONE_GROUPS("eu"));

// SET_ZONE_GROUPS() with no arguments does nothing.
D("example.biz", REGISTRAR(), SERVICE("bind"), SET_ZONE_GROUPS());
