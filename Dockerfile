# syntax=docker/dockerfile:1

# The build stage compiles a static binary.
FROM golang:1.22 AS build
ENV GOTOOLCHAIN=local \
    CGO_ENABLED=0 \
    TZ=UTC
WORKDIR /src
COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal
RUN go build -trimpath -ldflags="-s -w" -o /out/zaiqing ./cmd/zaiqing

# The verify stage runs the same checks the project runs on a workstation.
FROM build AS verify
RUN test -z "$(gofmt -l .)"
RUN go vet ./...
RUN go test ./... -count=1

# The runtime stage carries nothing but the binary.
FROM scratch AS runtime
COPY --from=build /out/zaiqing /zaiqing
EXPOSE 8850
USER 65532:65532
ENTRYPOINT ["/zaiqing"]
CMD ["overview"]
