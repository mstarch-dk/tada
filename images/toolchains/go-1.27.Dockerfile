# Go with golangci-lint, and a C compiler for cgo and the race detector. The
# standard library reads the lists of media-types and netbase.
# packages: g++ gcc libc6-dev media-types netbase pkgconf
COPY --from=golang:1.27.5@sha256:3e9fdd830830e9c6005d172aefd8a14aa1fd193c9975c6cb244b7810173f6d1a /usr/local/go /usr/local/go
# Another version would come from the internet, which a sandbox does not have.
ENV GOTOOLCHAIN=local PATH=/usr/local/go/bin:$PATH
COPY --from=golangci/golangci-lint:v2.16.0@sha256:8e228091f8898f4c47250baee41ec2a45efe3a4e8d34872a3d041b05ce86ff93 /usr/bin/golangci-lint /usr/local/bin/golangci-lint
