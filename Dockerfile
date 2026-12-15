FROM golang:1.27.5-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./
COPY data/ data/
COPY public/ public/
RUN CGO_ENABLED=0 go build -mod=readonly -trimpath -ldflags="-s -w" -o /countries .

FROM scratch
COPY --from=build /countries /countries
USER 65532:65532
ENV PORT=3000
EXPOSE 3000
ENTRYPOINT ["/countries"]
