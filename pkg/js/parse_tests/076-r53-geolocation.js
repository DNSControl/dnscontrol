D("foo.com", "none",
    A("www", "192.0.2.1", R53_GEO({
        country: "DE"
    }, "de")),
    A("www", "192.0.2.2", R53_GEO({
        continent: "EU"
    }, "eu")),
    A("www", "192.0.2.3", R53_GEO({
        country: "US",
        subdivision: "CA"
    }, "ca")),
    A("www", "192.0.2.4", R53_GEO({
        country: "*"
    }, "default")),
    A("api", "192.0.2.5", R53_GEO({
        country: "DE"
    }, "api-de"), R53_HEALTH_CHECK_ID("12345678-1234-1234-1234-123456789012")),
    R53_ALIAS("app", "A", "alb-eu.eu-central-1.elb.amazonaws.com.", R53_ZONE("Z215JYRZR1TBD5"), R53_GEO({
        continent: "EU"
    }, "app-eu")),
    CNAME("cdn", "eu.cdn.example.net.", R53_GEO({
        continent: "EU"
    }, "cdn-eu")),
);
