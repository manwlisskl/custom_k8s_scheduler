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

# Build the manager binary
FROM golang:1.24 AS builder

WORKDIR /workspace

# 1) Cache Go modules
COPY go.mod go.sum ./
RUN go mod download

# 2) Copy the rest of the source
COPY . .

# 3) Let buildx inject target platform
ARG TARGETOS
ARG TARGETARCH

RUN echo "Building for ${TARGETOS}/${TARGETARCH}"

# 4) Build the binary WITHOUT -a (no full rebuild)
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
    go build -trimpath -o manager cmd/main.go

############################
# Final Image
############################
FROM gcr.io/distroless/static:nonroot

WORKDIR /
COPY --from=builder /workspace/manager .

USER 65532:65532

ENTRYPOINT ["/manager"]
