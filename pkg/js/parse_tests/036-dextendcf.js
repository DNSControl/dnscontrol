D("foo.com", REGISTRAR("Third-Party"), SERVICE("Cloudflare"));
D_EXTEND("sub.foo.com",
    A("test1.foo.com", "10.2.3.1"),
    A("test2.foo.com", "10.2.3.2"),
    A("test3.foo.com", "10.2.3.3"),
    CF_REDIRECT("test1.foo.com", "https://goo.com/$1"),
    CF_TEMP_REDIRECT("test2.foo.com", "https://goo.com/$1"),
    CF_WORKER_ROUTE("test3.foo.com", "test-worker"),
);
