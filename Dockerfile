# Copyright (c) 2025 UOWM
# 
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
# 
#     http://www.apache.org/licenses/LICENSE-2.0
# 
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.
# 
# SPDX-License-Identifier: Apache-2.0
# 
# Contributors:
#    Athanasios Liatifis - lead developer, quality checks
#    Emmanouil Skoularikis - developer, initial Dockerfile setup
#    Dimitrios Pliatsios - developer, Dockerfile testing
#    Panagiotis Sarigiannidis - academic supervision

# Run the compiler natively on the host
# Run the compiler natively on the host
FROM --platform=$BUILDPLATFORM golang:1.24 AS builder

WORKDIR /workspace

# 1) Cache Go modules using a cache mount
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download

# 2) Copy the rest of the source
COPY . .

# 3) Let buildx inject target platform
ARG TARGETOS
ARG TARGETARCH

# 4) Build natively for the target architecture
RUN --mount=type=cache,target=/root/.cache/go-build \
    --mount=type=cache,target=/go/pkg/mod \
    CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
    go build -trimpath -o manager cmd/main.go && \
    CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
    go build -trimpath -o scheduler cmd/scheduler/main.go

FROM gcr.io/distroless/static:nonroot

WORKDIR /

COPY --from=builder /workspace/manager .
COPY --from=builder /workspace/scheduler .

USER 65532:65532

ENTRYPOINT ["/manager"]
