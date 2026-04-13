# Multi-stage build shared by every service. Pass --build-arg SERVICE=<name>
# (api-gateway, ingestion, embedding, vectorstore, llm-gateway, rag) to pick
# which cmd/ to compile. One Dockerfile means one place to upgrade Go,
# rotate the base image, or change build flags.

FROM golang:1.22-alpine AS build
ARG SERVICE
WORKDIR /src
# Copy module files first so dependency layer is cached. We have no deps
# but the layout still keeps cache hits stable.
COPY go.mod ./
RUN go mod download
COPY . .
# CGO disabled and a fully static binary so the final image can be FROM
# scratch — no libc, no shell, smallest possible attack surface.
RUN CGO_ENABLED=0 GOOS=linux go build \
    -ldflags="-s -w" \
    -o /out/app ./cmd/${SERVICE}
# Create an empty /out/data directory owned by nonroot (uid 65534) so the
# runtime image has a writable mount point for the vectorstore snapshot.
RUN mkdir -p /out/data && chown 65534:65534 /out/data

FROM gcr.io/distroless/static:nonroot
WORKDIR /app
COPY --from=build /out/app /app/app
COPY --from=build --chown=nonroot:nonroot /out/data /data
USER nonroot:nonroot
EXPOSE 8080
ENTRYPOINT ["/app/app"]