# Installation

Building a program that uses cpsatgo needs three things:

| Requirement | Notes |
| --- | --- |
| Go 1.25 or newer | `go version` |
| A C compiler | Xcode Command Line Tools on macOS, `gcc` or `build-essential` on Linux |
| OR-Tools 9.15, library and headers | Not bundled. See below |

A program you build uses the OR-Tools that is installed where it runs.

## macOS

```bash
brew install or-tools
go get github.com/egoisutolabs/cpsatgo/cpsat
```

Homebrew's folders are found without any settings.

## Linux

Download the C++ file for your system from the
[OR-Tools 9.15 release](https://github.com/google/or-tools/releases/tag/v9.15).
Google's downloads are only for x86-64 (amd64) processors. On Ubuntu 24.04:

```bash
curl -fLO https://github.com/google/or-tools/releases/download/v9.15/or-tools_amd64_ubuntu-24.04_cpp_v9.15.6755.tar.gz
sudo mkdir -p /opt/or-tools
sudo tar -xzf or-tools_amd64_ubuntu-24.04_cpp_v9.15.6755.tar.gz -C /opt/or-tools --strip-components=1
```

Then set the location as described next, and run `go get` as above.

## OR-Tools in another location

Go reads these when it builds, so set them in the shell that runs `go build`,
`go test` or `go run`:

```bash
export CGO_CFLAGS="-I/opt/or-tools/include"
export CGO_LDFLAGS="-L/opt/or-tools/lib -Wl,-rpath,/opt/or-tools/lib"
```

The `-rpath` part records the folder in your program, so that it finds the
library when it runs.

## Check that it works

```bash
go test github.com/egoisutolabs/cpsatgo/cpsat
```

## Containers

This Dockerfile builds the program in the current folder, which needs a `go.mod`
and a `go.sum`. The last stage has only the program and the libraries that it
needs, which makes the image less than half as large as with all of OR-Tools:

```dockerfile
FROM golang:1-bookworm AS build
RUN mkdir /opt/or-tools && curl -fsSL https://github.com/google/or-tools/releases/download/v9.15/or-tools_amd64_debian-12_cpp_v9.15.6755.tar.gz \
    | tar -xz -C /opt/or-tools --strip-components=1
ENV CGO_CFLAGS="-I/opt/or-tools/include" CGO_LDFLAGS="-L/opt/or-tools/lib -Wl,-rpath,/opt/or-tools/lib"
WORKDIR /src
COPY . .
RUN go build -o /app .
# Keep only the libraries that the program needs.
RUN mkdir /needed && ldd /app | awk '$3 ~ "^/opt/or-tools/" { print $3 }' | xargs cp -L -t /needed

FROM debian:12-slim
COPY --from=build /needed /opt/or-tools/lib
COPY --from=build /app /app
CMD ["/app"]
```

```bash
docker build -t my-program .
docker run --rm my-program
```

If you change it:

- The OR-Tools download must be for the same Linux version as both images. Here
  that is Debian 12, which is called `bookworm`. With a download for a newer
  version, the build stops with errors such as
  `undefined reference to ...@GLIBC_2.38`.
- Keep OR-Tools in the same folder in both stages, because `-rpath` records that
  folder in the program.
- The Go image must be at least as new as the `go` line in your `go.mod`.
  `golang:1-bookworm` is the newest Go 1 release.

## Build errors

**`'ortools/sat/c_api/cp_solver_c.h' file not found`**
OR-Tools is not installed, or it is in another location and `CGO_CFLAGS` is not
set.

**`library 'ortools' not found`** or **`cannot find -lortools`**
The same for `CGO_LDFLAGS`.

**`Solve undefined (type *cpsat.Model has no field or method Solve)`**
cgo is off. This happens when `CGO_ENABLED=0` is set, when Go finds no C
compiler, and when you build for another system.

**`Library not loaded`** or **`error while loading shared libraries`**
The program was built but cannot find OR-Tools when it runs. Add the `-rpath`
part and build again. In a container, the last stage also needs the libraries;
see [Containers](#containers).
