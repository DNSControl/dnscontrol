#!/bin/bash

export END


function calculate_short() {
	# The goal is to include 5 minutes worth of tests.
	# Values were last calibrated (reduce-only) against the full-suite timings
	# of runs 48093799272 and 47851315018, targeting a test step of <=270s.
	case "$1" in

    # The reason for most of these is "the provider is slow".

		ALIDNS) END=34 ;; # Tests 35 and 38 alone take ~2.3 minutes.
		AZURE_DNS) END=55 ;;
		BUNNY_DNS) END=97 ;;
		CLOUDFLAREAPI) END=41 ;;
		CNR) END=38 ;;
		DNSIMPLE) END=20 ;;
		GANDI_V5) END=80 ;;
		HEDNS) END=20 ;;
		HOSTINGDE) END=20 ;;
		MYTHICBEASTS) END=46 ;;
		NAMEOCEAN) END=95 ;;
		NETLIFY) END=37 ;;
		TRANSIP) END=80 ;;
		VULTR) END=20 ;; # Avoid test 35 (pager101)

		*) END=999 ;;
	esac
}

function calculate_long() {
	# The goal is to include all tests, but no more than 30 minutes.
	case "$1" in

		HEDNS) END=50 ;;
		HOSTINGDE) END=80 ;;
		VULTR) END=34 ;; # Avoid test 35 (pager101)

		*) END=999 ;;
	esac
}

function calculate_capped() {
	# Overrides for specific providers.
	case "$1" in
		BIND) # BIND is very fast. We always run all the tests.
		END=999 ;;

		VERCEL) # VERCEL it limited to 100 updates per hour. Never run more than the first few tests.
	  END=3 ;;

	esac
}

calculate_"$1" "$2"
calculate_capped "$2"
echo "$END"

exit 0
