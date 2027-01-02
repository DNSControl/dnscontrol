D("other.org", REGISTRAR("gandi"), SERVICE("gandi2"), SERVICE("gandi"), SET_ZONE_GROUPS("primary"));
D("example.com", REGISTRAR(), SERVICE("bind"), SERVICE("gandi"), SET_ZONE_GROUPS("primary", "eu"));
D("example.com!inside", REGISTRAR(), SERVICE("bind"));
D("parked.net", REGISTRAR("gandi"));
D("slow.org", REGISTRAR(), SERVICE("slow"));
