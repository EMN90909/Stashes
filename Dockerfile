# Native Noqeri Stashes API image. The C++ file is only the bootstrap transport
# adapter; package policy and route contracts remain in src/*.noqeri.
FROM debian:bookworm-slim AS build
RUN apt-get update \
 && apt-get install -y --no-install-recommends g++ libcurl4-openssl-dev ca-certificates \
 && rm -rf /var/lib/apt/lists/*
WORKDIR /src
COPY server/stashes_api.cpp server/stashes_api.cpp
RUN g++ -std=c++20 -O2 -flto -DNDEBUG -Wall -Wextra -Wpedantic \
    server/stashes_api.cpp -lcurl -o /usr/local/bin/stashes-api

FROM debian:bookworm-slim
RUN apt-get update \
 && apt-get install -y --no-install-recommends libcurl4 ca-certificates \
 && rm -rf /var/lib/apt/lists/* \
 && useradd --system --uid 10001 --no-create-home stashes
COPY --from=build /usr/local/bin/stashes-api /usr/local/bin/stashes-api
USER stashes
EXPOSE 10000
ENTRYPOINT ["/usr/local/bin/stashes-api"]
