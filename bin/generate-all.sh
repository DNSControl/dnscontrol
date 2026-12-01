#!/bin/sh

echo ========== go fmt
go fmt ./...

echo ========== prettier
if command -v prettier >/dev/null 2>&1; then
  prettier --write pkg/js/helpers.js
else
  echo "prettier not found, skipping. To install it:"
  echo "  macOS:  brew install prettier"
  echo "  Other:  npm install --global prettier"
  echo "  See https://prettier.io/docs/install"
fi

echo ========== bin/fmtjson-all.sh
bin/fmtjson-all.sh

# dnsconfig.js-compatible files:
echo ========== fmt parse_tests
for i in pkg/js/parse_tests/*.js ; do dnscontrol fmt -i $i -o $i ; done

echo ========== go generate
go generate ./...

echo ========== go mod tidy
go mod tidy

echo ========== go fix ./...
go fix ./...

echo ==== Running golangci-lint run ./...
if command -v golangci-lint >/dev/null 2>&1; then
  golangci-lint run ./...
  else
  echo "golangci-lint not found, skipping"
fi

echo ==== Running staticcheck ./...
if command -v staticcheck >/dev/null 2>&1; then
  staticcheck ./...
else
  echo "staticcheck not found, skipping"
fi

# NOTE:
# This is one way to make sure Unicode chars haven't crept into pkg/js/parse_tests
# pcre2grep --color='auto' -n '[^\x00-\x7F]' $(find * . -type f -name \*.json)

