#!/bin/sh
# The Go quality gate of this module (ukubi-go README, "The gate"). [base]: a ref or a sha; default the CI event's, or origin/main.
GOWORK=off exec go tool -modfile=dev/gate/go.mod ukubicheck gate "$@"
