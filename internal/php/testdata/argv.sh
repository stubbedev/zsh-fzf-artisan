#!/bin/sh
pwd
for arg in "$@"; do
  printf '%s\n' "$arg"
done
cat
