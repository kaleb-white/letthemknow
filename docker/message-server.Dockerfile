FROM alpine:latest AS init

RUN apk add go

# Pull in dependencies
COPY message-server/go.mod /message-server/go.mod
RUN cd /message-server && go mod download && cd /

# Copy over code
COPY message-server/ /message-server/


###### Test ######
FROM alpine:latest AS test 

RUN apk add go sqlite

COPY --from=init /message-server /message-server

# Mkdir for data, don't persist
RUN mkdir -p /data/ && touch /data/db.sqlite && mkdir -p /data/tmp

WORKDIR /message-server

ENV CGO_ENABLED=1
# Note: cannot use catchall ./... here: go build will not exit until all packages are built if build all files are specified
RUN --mount=type=cache,target="/root/.cache/go-build" go build -x -race dependencies.go routes.go main.go

CMD ["go", "test", "./..."]

###### Build ######
FROM alpine:latest AS build

RUN apk add go && \
		apk add sqlite

WORKDIR /message-server


COPY --from=init /message-server/go.* /message-server/

RUN go mod download

COPY --from=init /message-server /message-server

ENV CGO_ENABLED=1
RUN --mount=type=cache,target="/root/.cache/go-build" go build -race -o /bin/message-server ./*.go 

###### Run ######
FROM alpine:latest AS api

# Source env
COPY ../.env .
RUN set -a && source .env && set +a

# Persist data
VOLUME /data/
RUN mkdir -p /data/ && touch /data/db.sqlite

COPY --from=build /bin/message-server /bin/message-server

CMD ["sh", "-c", "set -a && source .env && set +a && /bin/message-server 2>&1"]
